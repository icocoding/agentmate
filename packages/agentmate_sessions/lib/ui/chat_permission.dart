import 'package:flutter/material.dart';

import 'overlays.dart';

import 'permission_picker.dart';

import '../agentmate_sessions.dart';

import 'language.dart';

export 'permission_picker.dart' show SessionAccess;

enum ChatPermission {
  request(
    ('请求批准', 'Request approval'),
    (
      '编辑工作区以外的文件或访问网络前询问你。',
      'Ask before editing files outside the workspace or accessing the network.',
    ),
    Icons.front_hand_outlined,
  ),
  auto(
    ('替我批准', 'Approve for me'),
    (
      '由 Codex 审查操作，必要时再询问你。',
      'Codex reviews operations for you and asks when needed.',
    ),
    Icons.terminal_rounded,
  ),
  full(
    ('完全访问', 'Full access'),
    (
      '允许访问整台电脑和网络，风险较高。',
      'Allows access to your whole computer and the network.',
    ),
    Icons.gpp_maybe_outlined,
  ),
  custom(
    ('自定义', 'Custom'),
    (
      '使用电脑上 config.toml 中的项目配置。',
      'Use the project\'s settings from config.toml on your computer.',
    ),
    Icons.settings_outlined,
  ),
  dshReadOnly(
    ('只读', 'Read only'),
    (
      '文件沙箱默认为只读，DSH 发起的授权逐次确认。',
      'The file sandbox is read only by default. Confirm DSH requests individually.',
    ),
    Icons.lock_outline,
    'read-only',
  ),
  dshWorkspaceWrite(
    ('工作区写入', 'Workspace write'),
    (
      '允许修改工作区内的文件，DSH 发起的授权逐次确认。',
      'Allow changes to workspace files and confirm DSH requests individually.',
    ),
    Icons.edit_outlined,
    'workspace-write',
  ),
  dshFullAccess(
    ('完全访问', 'Full access'),
    (
      '解除 DSH 文件沙箱限制，工具操作无需逐次审批。',
      'Disable the DSH file sandbox and run tools without asking each time.',
    ),
    Icons.gpp_maybe_outlined,
    'danger-full-access',
  );

  const ChatPermission(
    this._labels,
    this._descriptions,
    this.icon, [
    this._wire,
  ]);
  final (String, String) _labels, _descriptions;
  String label(BuildContext context) =>
      context.agmaText(_labels.$1, _labels.$2);
  String description(BuildContext context) =>
      context.agmaText(_descriptions.$1, _descriptions.$2);
  final IconData icon;
  final String? _wire;
  String get wireValue => _wire ?? name;
  bool get fullAccess => this == full || this == dshFullAccess;
  bool get needsConfirmation => fullAccess || this == custom;

  static ChatPermission? fromDSH(String? value) => switch (value) {
    'read-only' => dshReadOnly,
    'workspace-write' => dshWorkspaceWrite,
    'danger-full-access' || 'full-access' || 'unrestricted' => dshFullAccess,
    _ => null,
  };
}

class PermissionPicker extends StatelessWidget {
  const PermissionPicker({
    super.key,
    required this.load,
    required this.selected,
    required this.onChanged,
    this.creating = false,
    this.compact = false,
    this.readOnly = false,
    this.steering = false,
    this.harness = false,
    this.current = SessionAccess.unknown,
    this.readOnlyTooltip,
  });

  final Future<Json> Function() load;
  final ChatPermission? selected;
  final SessionAccess current;
  final ValueChanged<ChatPermission?>? onChanged;
  final bool creating, readOnly, steering, compact, harness;
  final String? readOnlyTooltip;

  Future<void> _open(BuildContext context) async {
    final result = await showAgmaSheet<({ChatPermission? mode})>(
      context: context,
      showDragHandle: true,
      useSafeArea: true,
      isScrollControlled: true,
      builder: (_) => _PermissionSheet(picker: this),
    );
    if (context.mounted && result != null) onChanged?.call(result.mode);
  }

  @override
  Widget build(BuildContext context) {
    if (!harness && !readOnly) {
      return CodexPermissionPicker(
        load: load,
        selected: selected == null
            ? null
            : CodexPermission.values.byName(selected!.name),
        current: current,
        onChanged: onChanged == null
            ? null
            : (mode) => onChanged?.call(
                mode == null ? null : ChatPermission.values.byName(mode.name),
              ),
        creating: creating,
        compact: compact,
        readOnly: readOnly,
        steering: steering,
      );
    }
    final mode = selected;
    final colors = Theme.of(context).colorScheme;
    final tooltip = readOnly
        ? (readOnlyTooltip ??
              context.agmaText('只读会话', 'Read-only conversation'))
        : steering
        ? context.agmaText(
            '引导当前执行时沿用本轮权限',
            'Steering uses this turn\'s permissions',
          )
        : harness
        ? context.agmaText('设置 DSH 会话权限', 'Set DSH conversation permissions')
        : context.agmaText('设置会话权限', 'Set conversation permissions');
    if (compact) {
      return CompactPermissionButton(
        tooltip: tooltip,
        locked: readOnly,
        label: readOnly
            ? context.agmaText('只读', 'Read only')
            : creating
            ? mode?.label(context)
            : null,
        access: creating ? SessionAccess.fromWire(mode?.wireValue) : current,
        selected: selected != null,
        onPressed: readOnly || steering || onChanged == null
            ? null
            : () => _open(context),
      );
    }
    return Tooltip(
      message: tooltip,
      child: TextButton.icon(
        style: TextButton.styleFrom(
          visualDensity: VisualDensity.compact,
          foregroundColor: mode?.fullAccess == true
              ? colors.error
              : selected == null
              ? colors.onSurfaceVariant
              : colors.primary,
        ),
        onPressed: readOnly || steering || onChanged == null
            ? null
            : () => _open(context),
        icon: Icon(
          readOnly ? Icons.lock_outline : mode?.icon ?? Icons.shield_outlined,
          size: 17,
        ),
        label: Text(
          readOnly
              ? context.agmaText('只读', 'Read only')
              : steering
              ? context.agmaText('本轮权限', 'Current turn permissions')
              : mode?.label(context) ?? context.agmaText('权限', 'Permissions'),
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
        ),
      ),
    );
  }
}

class _PermissionSheet extends StatefulWidget {
  const _PermissionSheet({required this.picker});
  final PermissionPicker picker;
  @override
  State<_PermissionSheet> createState() => _PermissionSheetState();
}

class _PermissionSheetState extends State<_PermissionSheet> {
  late Future<Json> _available = _load();
  Future<Json> _load() async {
    final reply = await widget.picker.load();
    return {
      'available': object(reply['available']),
      'current': optionalField(reply, 'current'),
    };
  }

  Future<void> _choose(ChatPermission? mode) async {
    if (mode != null && mode.needsConfirmation) {
      final full = mode.fullAccess;
      final confirmed = await showAgmaDialog<bool>(
        context: context,
        builder: (context) => AlertDialog(
          title: Text(
            full
                ? context.agmaText('允许完全访问？', 'Allow full access?')
                : context.agmaText(
                    '使用电脑上的权限配置？',
                    'Use the permissions configured on your computer?',
                  ),
          ),
          content: Text(
            mode == ChatPermission.dshFullAccess
                ? context.agmaText(
                    'DSH 可修改工作区外的文件，工具操作无需逐次审批。发送后，后续轮次也会沿用此权限。',
                    'DSH can modify files outside the workspace and run tools without asking each time. This permission also applies to later turns.',
                  )
                : full
                ? context.agmaText(
                    'Codex 可在工作区外读写文件、执行命令和访问网络，无需逐次批准。发送后，后续轮次也会沿用此权限。',
                    'Codex can read and write files outside the workspace, run commands, and access the network without asking each time. This permission also applies to later turns.',
                  )
                : context.agmaText(
                    '此项目的 config.toml 可能允许完全访问电脑和网络。请确认你了解配置内容。发送后，后续轮次也会沿用此权限。',
                    'This project\'s config.toml may allow full access to your computer and the network. Confirm that you understand the configuration. This also applies to later turns.',
                  ),
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context, false),
              child: Text(context.agmaText('取消', 'Cancel')),
            ),
            FilledButton(
              onPressed: () => Navigator.pop(context, true),
              child: Text(
                full
                    ? context.agmaText('确认完全访问', 'Confirm full access')
                    : context.agmaText('确认使用配置', 'Use configuration'),
              ),
            ),
          ],
        ),
      );
      if (!mounted || confirmed != true) return;
    }
    if (mounted) Navigator.pop(context, (mode: mode));
  }

  @override
  Widget build(BuildContext context) {
    final picker = widget.picker;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return SafeArea(
      top: false,
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxHeight: MediaQuery.sizeOf(context).height * .76,
        ),
        child: FutureBuilder<Json>(
          future: _available,
          builder: (context, snapshot) {
            final error = snapshot.error;
            final ready =
                snapshot.connectionState == ConnectionState.done &&
                snapshot.hasData;
            final locked =
                error is CodedFailure && error.code == 'PERMISSION_NOT_LOADED';
            final available = snapshot.data?['available'] as Json?;
            final current =
                ChatPermission.fromDSH(snapshot.data?['current'] as String?) ??
                switch (picker.current) {
                  SessionAccess.workspace => ChatPermission.dshWorkspaceWrite,
                  SessionAccess.readOnly => ChatPermission.dshReadOnly,
                  SessionAccess.full => ChatPermission.dshFullAccess,
                  _ => null,
                };
            final modes = picker.harness
                ? const [
                    ChatPermission.dshReadOnly,
                    ChatPermission.dshWorkspaceWrite,
                    ChatPermission.dshFullAccess,
                  ]
                : const [
                    ChatPermission.request,
                    ChatPermission.auto,
                    ChatPermission.full,
                    ChatPermission.custom,
                  ];
            Widget option(ChatPermission? mode) {
              final allowed =
                  mode == null || (ready && available?[mode.wireValue] == true);
              final checked = picker.selected == mode;
              final danger = mode?.fullAccess == true;
              final color = !allowed
                  ? theme.disabledColor
                  : danger
                  ? colors.error
                  : checked
                  ? colors.primary
                  : null;
              return ListTile(
                enabled: allowed,
                leading: Icon(
                  mode?.icon ?? Icons.shield_outlined,
                  color: color,
                ),
                title: Text(
                  mode == ChatPermission.custom
                      ? context.agmaText(
                          '自定义 (config.toml)',
                          'Custom (config.toml)',
                        )
                      : mode?.label(context) ??
                            (picker.creating
                                ? (picker.harness
                                      ? context.agmaText(
                                          '跟随 DSH 默认设置',
                                          'Use DSH default',
                                        )
                                      : context.agmaText(
                                          '跟随宿主默认设置',
                                          'Use host default',
                                        ))
                                : context.agmaText(
                                    '沿用会话权限',
                                    'Keep conversation permissions',
                                  )),
                  style: TextStyle(color: color),
                ),
                subtitle: mode == null
                    ? (current == null
                          ? null
                          : Text(
                              picker.harness
                                  ? (context.agmaUsesChinese
                                        ? '当前 · ${current.label(context)}'
                                        : 'Current · ${current.label(context)}')
                                  : (context.agmaUsesChinese
                                        ? '当前会话 · ${current.label(context)}'
                                        : 'Current session · ${current.label(context)}'),
                            ))
                    : Text(
                        !allowed && ready
                            ? context.agmaText(
                                '当前宿主未提供此选项',
                                'The host does not offer this option',
                              )
                            : mode.description(context),
                      ),
                trailing: checked
                    ? Icon(Icons.check_rounded, color: color)
                    : null,
                onTap: allowed ? () => _choose(mode) : null,
              );
            }

            return ListView(
              shrinkWrap: true,
              padding: const EdgeInsets.fromLTRB(6, 0, 6, 12),
              children: [
                Text(
                  picker.harness
                      ? context.agmaText(
                          'DSH 会话权限',
                          'DSH conversation permissions',
                        )
                      : context.agmaText(
                          '应如何批准 Codex 操作？',
                          'How should Codex operations be approved?',
                        ),
                  textAlign: TextAlign.center,
                  style: theme.textTheme.titleMedium,
                ),
                const SizedBox(height: 6),
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 16),
                  child: Text(
                    picker.creating
                        ? context.agmaText(
                            '发送首条消息时生效。',
                            'Applies when you send the first message.',
                          )
                        : context.agmaText(
                            '发送下一轮消息时切换，后续沿用。',
                            'Applies when you send the next turn and stays selected.',
                          ),
                    textAlign: TextAlign.center,
                    style: theme.textTheme.bodySmall,
                  ),
                ),
                const SizedBox(height: 8),
                option(null),
                if (snapshot.connectionState != ConnectionState.done)
                  Padding(
                    padding: EdgeInsets.all(16),
                    child: Text(
                      context.agmaText(
                        '正在读取可用权限…',
                        'Loading available permissions…',
                      ),
                    ),
                  )
                else if (error != null) ...[
                  Padding(
                    padding: const EdgeInsets.all(16),
                    child: Text(
                      error is CodedFailure && error.code != 'BAD_REQUEST'
                          ? agmaFailureText(context, error)
                          : context.agmaText(
                              '当前连接无法提供权限设置，请确认 Proxy 已更新。',
                              'This connection does not report permissions. Check that Agma Proxy is up to date.',
                            ),
                    ),
                  ),
                  if (!locked)
                    TextButton(
                      onPressed: () {
                        setState(() {
                          _available = _load();
                        });
                      },
                      child: Text(context.agmaText('重试', 'Retry')),
                    ),
                ] else
                  for (final mode in modes) ...[
                    const Divider(height: 1, indent: 56, endIndent: 16),
                    option(mode),
                  ],
              ],
            );
          },
        ),
      ),
    );
  }
}
