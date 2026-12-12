#!/usr/bin/env python3

import yaml

SPEC_PATH = 'api/openapi.yaml'

# Load the spec file
with open(SPEC_PATH, 'r') as file:
    data = yaml.load(file, Loader=yaml.CLoader)

# Traverse schemas
if 'components' in data and 'schemas' in data['components']:
    for name, schema in data['components']['schemas'].items():
        if 'properties' in schema:
            # List to store dynamically found nullable properties
            dynamic_non_required_props = []

            # Remove "null" item from nullable enums
            for propName, prop in schema['properties'].items():
                if 'enum' in prop and None in prop['enum']:
                    prop['enum'].remove(None)
                if 'properties' in prop and 'value' in prop['properties'] and 'enum' in prop['properties']['value'] and None in prop['properties']['value']['enum']:
                    prop['properties']['value']['enum'].remove(None)

                # If property is nullable, add to non-required props
                if prop.get('nullable', False):
                    dynamic_non_required_props.append(propName)

            # Fix nullable types
            nullable_types = [
                'parent_device',
                'primary_ip',
            ]

            for ntype in nullable_types:
                if ntype in schema['properties']:
                    schema['properties'][ntype]['nullable'] = True
                    # Add to non-required if marked as nullable
                    if ntype not in dynamic_non_required_props:
                        dynamic_non_required_props.append(ntype)

            # Fix non-nullable types
            # See: https://github.com/OpenAPITools/openapi-generator/issues/18006
            non_nullable_types = [
                'front_image',
                'rear_image',
            ]

            for ntype in non_nullable_types:
                if ntype in schema['properties']:
                    if schema['properties'][ntype]['format'] == 'binary':
                        schema['properties'][ntype].pop('nullable', None)

        # Combine the original non-required props with dynamically found nullable properties
        non_required_props = [
            'devicetype_count',
            'device_count',
            'virtualmachine_count',
            'prefix_count',
            'vlan_count',
            'display_url',
            'user_count',
            'aggregate_count',
            'asn_count',
            'choices_count',
            'circuit_count',
            'cluster_count',
            'contact_count',
            'file_count',
            'interface_count',
            'inventoryitem_count',
            'ipaddress_count',
            'member_count',
            'platform_count',
            'powerfeed_count',
            'provider_count',
            'rack_count',
            'site_count',
            'tenant_count',
            'terminations_count',
            'tunnel_count',
            'vrf_count',
            'wirelesslan_count',
            'created',  # for sites
            'provider_count', # ASNs
            'cable_end', # issue #195
            'allocated_vcpus', # issue #199
            'allocated_memory', # issue #199
            'allocated_disk', # issue #199
            'tagged_items', # issue #205
        ] + dynamic_non_required_props

        if 'required' in schema:
            # Filter out nullable properties from the required list
            schema['required'] = [prop for prop in schema['required'] if prop not in non_required_props]

# Add required fields to the Device schema
data['components']['schemas']['Device']['required'] = [
    'id',
    'url',
    'display',
    'name',
    'description',
]

# The generator wraps a $ref to a named array schema in one more slice, which made
# VLANGroup.VidRanges [][][]int32 (issue #222). Inline the 2-int range instead.
def inline_schema(node, name, schema):
    if isinstance(node, dict):
        for key, value in node.items():
            if isinstance(value, dict) and value.get('$ref') == '#/components/schemas/' + name:
                node[key] = dict(schema)
            else:
                inline_schema(value, name, schema)
    elif isinstance(node, list):
        for item in node:
            inline_schema(item, name, schema)

for name in ('IntegerRange', 'IntegerRangeRequest'):
    schema = data['components']['schemas'].pop(name, None)
    if schema is not None:
        inline_schema(data, name, schema)

# The start cursor takes an object ID, and object IDs are int64 since NetBox 4.7.4.
for path in data['paths'].values():
    for operation in path.values():
        for param in operation.get('parameters', []) if isinstance(operation, dict) else []:
            if param.get('name') == 'start' and param.get('schema', {}).get('type') == 'integer':
                param['schema']['format'] = 'int64'

# Since NetBox 4.4, a create body is oneOf(object, array of object), but the 201 response
# is typed as one object, so the generated client cannot decode a bulk create's reply.
# Collapse each to the single object: create calls keep the v4.3 setter, and bulk
# creation stays a raw request.
def single_of_bulk(schema):
    one_of = schema.get('oneOf') if isinstance(schema, dict) else None
    if not one_of or len(one_of) != 2:
        return None
    single, bulk = one_of
    if '$ref' in single and bulk.get('type') == 'array' and bulk.get('items') == single:
        return single
    return None

for path in data['paths'].values():
    for operation in path.values():
        if not isinstance(operation, dict):
            continue
        for media in operation.get('requestBody', {}).get('content', {}).values():
            single = single_of_bulk(media.get('schema'))
            if single is not None:
                media['schema'] = single

# The generator names an inline schema after the first property that uses it and reuses
# that name for every identical schema, so the name depends on walk order and changes
# when a release adds a schema earlier in the walk. Each ID-or-object reference becomes
# a component named after its target (SiteRef), and each string-or-empty-string field a
# plain string. An inline oneOf of any other form stops the build rather than getting
# an order-dependent name.
schemas = data['components']['schemas']

def ref_target(alt):
    if '$ref' in alt:
        return alt['$ref']
    all_of = alt.get('allOf')
    if isinstance(all_of, list) and len(all_of) == 1 and '$ref' in all_of[0]:
        return all_of[0]['$ref']
    return None

def stable_ref(one_of):
    if len(one_of) != 2:
        return None
    ids = [a for a in one_of if a.get('type') == 'integer' and a.get('format') == 'int64']
    targets = [ref_target(a) for a in one_of if ref_target(a)]
    if len(ids) != 1 or len(targets) != 1:
        return None
    target = targets[0].split('/')[-1]
    if not (target.startswith('Brief') and target.endswith('Request')):
        raise SystemExit(f'fix-spec: no stable name for a reference to {target}')
    name = target[len('Brief'):-len('Request')] + 'Ref'
    hoisted = {'oneOf': [{'type': 'integer', 'format': 'int64'}, {'$ref': targets[0]}]}
    if schemas.setdefault(name, hoisted) != hoisted:
        raise SystemExit(f'fix-spec: {name} already names another schema')
    return '#/components/schemas/' + name

def empty_or_string(one_of):
    if len(one_of) == 2 and all(a.get('type') == 'string' for a in one_of):
        if any(a.get('maxLength') == 0 for a in one_of):
            return max(a.get('maxLength', 0) for a in one_of)
    return None

def stabilize(prop, where):
    one_of = prop.get('oneOf')
    if not one_of:
        return
    ref = stable_ref(one_of)
    max_length = empty_or_string(one_of)
    del prop['oneOf']
    if ref is not None:
        if prop.get('nullable'):
            prop['allOf'] = [{'$ref': ref}]
        else:
            prop['$ref'] = ref
    elif max_length is not None:
        prop['type'] = 'string'
        prop['maxLength'] = max_length
    else:
        raise SystemExit(f'fix-spec: unrecognized inline oneOf at {where}')

for name, schema in list(schemas.items()):
    for prop_name, prop in schema.get('properties', {}).items():
        stabilize(prop, f'{name}.{prop_name}')
        if isinstance(prop.get('items'), dict):
            stabilize(prop['items'], f'{name}.{prop_name}[]')

# Save the spec file
with open(SPEC_PATH, 'w') as file:
    yaml.dump(data, file, Dumper=yaml.CDumper, sort_keys=False)