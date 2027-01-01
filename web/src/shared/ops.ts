export type Op =
  | 'get'
  | 'get_supported_dm'
  | 'get_instances'
  | 'get_supported_protocol'
  | 'set'
  | 'add'
  | 'delete'
  | 'operate';

export const OPS: { value: Op; label: string }[] = [
  { value: 'get', label: 'Get' },
  { value: 'get_supported_dm', label: 'GetSupportedDM' },
  { value: 'get_instances', label: 'GetInstances' },
  { value: 'get_supported_protocol', label: 'GetSupportedProtocol' },
  { value: 'set', label: 'Set' },
  { value: 'add', label: 'Add' },
  { value: 'delete', label: 'Delete' },
  { value: 'operate', label: 'Operate' },
];

export const TEMPLATE_OP_OPTIONS = OPS.filter((o) => o.value !== 'get_supported_protocol');

const GET_ARGS_BASE = {
  param_paths: ['Device.DeviceInfo.', 'Device.WiFi.Radio.1.Channel'],
};

const SUPPORTED_DM_ARGS = {
  obj_paths: ['Device.'],
  first_level_only: false,
  return_commands: true,
  return_events: true,
  return_params: true,
  return_unique_key_sets: true,
};

export const TEMPLATES: Record<Op, string> = {
  get: JSON.stringify({ ...GET_ARGS_BASE, max_depth: 0 }, null, 2),
  get_supported_dm: JSON.stringify(SUPPORTED_DM_ARGS, null, 2),
  get_instances: JSON.stringify(
    {
      obj_paths: ['Device.WiFi.Radio.', 'Device.WiFi.SSID.'],
      first_level_only: false,
    },
    null,
    2,
  ),
  get_supported_protocol: JSON.stringify({}, null, 2),
  set: JSON.stringify(
    {
      allow_partial: false,
      update_objs: [
        {
          obj_path: 'Device.WiFi.Radio.1.',
          param_settings: [{ param: 'Enable', value: 'false', required: false }],
        },
      ],
    },
    null,
    2,
  ),
  add: JSON.stringify(
    {
      allow_partial: false,
      create_objs: [
        {
          obj_path: 'Device.WiFi.SSID.',
          param_settings: [
            { param: 'SSID', value: 'Guest', required: true },
            { param: 'Enable', value: 'true', required: false },
          ],
        },
      ],
    },
    null,
    2,
  ),
  delete: JSON.stringify(
    {
      allow_partial: false,
      obj_paths: ['Device.WiFi.SSID.3.'],
    },
    null,
    2,
  ),
  operate: JSON.stringify(
    {
      command: 'Device.WiFi.Radio.1.GetStatistics()',
      command_key: 'cmd-1',
      send_resp: true,
      input_args: {},
    },
    null,
    2,
  ),
};

function versionAtLeast(version: string | undefined, major: number, minor: number): boolean {
  if (!version) return true;
  const m = /^(\d+)\.(\d+)$/.exec(version.trim());
  if (!m) return true;
  const vMajor = Number(m[1]);
  const vMinor = Number(m[2]);
  if (vMajor !== major) return vMajor > major;
  return vMinor >= minor;
}

// templateFor returns the request arguments template adapted to features
// introduced after the device's declared USP version.
export function templateFor(op: Op, version?: string): string {
  if (op === 'get' && !versionAtLeast(version, 1, 2)) {
    return JSON.stringify(GET_ARGS_BASE, null, 2);
  }
  if (op === 'get_supported_dm' && !versionAtLeast(version, 1, 2)) {
    return JSON.stringify(
      {
        obj_paths: SUPPORTED_DM_ARGS.obj_paths,
        first_level_only: SUPPORTED_DM_ARGS.first_level_only,
        return_commands: SUPPORTED_DM_ARGS.return_commands,
        return_events: SUPPORTED_DM_ARGS.return_events,
        return_params: SUPPORTED_DM_ARGS.return_params,
      },
      null,
      2,
    );
  }
  return TEMPLATES[op];
}
