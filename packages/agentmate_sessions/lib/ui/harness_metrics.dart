import 'package:flutter/material.dart';

import '../agentmate_sessions.dart' show Json, optionalCount;
import 'language.dart';

class HarnessUsageFooter extends StatelessWidget {
  const HarnessUsageFooter({super.key, required this.usage});

  final Json usage;

  @override
  Widget build(BuildContext context) {
    final tokens = usage['tokens'];
    final metrics = <String>[];
    if (tokens is Json) {
      final uncached = optionalCount(tokens, 'uncached_input_tokens') ?? 0;
      final output = optionalCount(tokens, 'output_tokens') ?? 0;
      final hit = optionalCount(tokens, 'cache_read_tokens') ?? 0;
      final written = optionalCount(tokens, 'cache_write_tokens') ?? 0;
      final input = uncached + hit + written;
      metrics.add(
        (context.agmaUsesChinese
            ? '用量 ${_formatTokens(input + output)} Token'
            : '${_formatTokens(input + output)} tokens used'),
      );
      if (input > 0) {
        metrics.add(
          (context.agmaUsesChinese
              ? '缓存命中 ${(hit * 100 / input).round()}%'
              : '${(hit * 100 / input).round()}% cache hit'),
        );
      }
    }
    final live = usage['context'];
    final used = live is Json ? live['used'] : usage['last_request_input'];
    final window = live is Json ? live['size'] : usage['context_window'];
    if (used is int && window is int && window > 0 && used >= 0) {
      final label = live is Json
          ? context.agmaText('上下文', 'Context')
          : context.agmaText('最近请求占用', 'Last request context');
      metrics.add('$label ${(used * 100 / window).round()}%');
    }
    if (metrics.isEmpty) return const SizedBox.shrink();

    final theme = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const Divider(height: 12),
        TextButton.icon(
          onPressed: () => showHarnessUsage(context, usage),
          style: TextButton.styleFrom(
            foregroundColor: theme.colorScheme.onSurfaceVariant,
            padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 6),
            alignment: AlignmentDirectional.centerStart,
          ),
          icon: const Icon(Icons.data_usage_rounded, size: 16),
          label: Text(metrics.join(' · '), style: theme.textTheme.labelMedium),
        ),
      ],
    );
  }
}

class HarnessBalanceAction extends StatelessWidget {
  const HarnessBalanceAction({super.key});

  @override
  Widget build(BuildContext context) => IconButton(
    tooltip: context.agmaText('DeepSeek 余额', 'DeepSeek balance'),
    icon: const Icon(Icons.account_balance_wallet_outlined),
    onPressed: () => _showHarnessBalance(context),
  );
}

Future<void> _showHarnessBalance(BuildContext context) =>
    showModalBottomSheet<void>(
      context: context,
      useSafeArea: true,
      showDragHandle: true,
      isScrollControlled: true,
      builder: (_) => const _BalanceSheet(),
    );

Future<void> showHarnessUsage(
  BuildContext context,
  Json? usage,
) => showModalBottomSheet<void>(
  context: context,
  useSafeArea: true,
  showDragHandle: true,
  isScrollControlled: true,
  builder: (_) {
    final tokens = usage?['tokens'];
    final current = usage?['context'];
    final lastRequest = usage?['last_request_input'];
    final window = usage?['context_window'];
    return _MetricSheet(
      title: context.agmaText('会话用量', 'Conversation usage'),
      children: [
        if (tokens is Json) ...[
          for (final (label, key) in [
            (
              context.agmaText('未缓存输入', 'Uncached input'),
              'uncached_input_tokens',
            ),
            (context.agmaText('输出', 'Output'), 'output_tokens'),
            (context.agmaText('缓存命中', 'Cache hit'), 'cache_read_tokens'),
            (context.agmaText('缓存写入', 'Cache write'), 'cache_write_tokens'),
          ])
            if (tokens[key] case final int count)
              _metric(label, '${_formatTokens(count)} Token'),
          if (current is Json || lastRequest is int) const Divider(height: 24),
        ],
        if (current is Json && current['used'] is int && current['size'] is int)
          _metric(
            context.agmaText('当前上下文', 'Current context'),
            '${_formatTokens(current['used'] as int)} / '
            '${_formatTokens(current['size'] as int)} Token',
          )
        else if (lastRequest is int) ...[
          _metric(
            context.agmaText('最近请求输入', 'Last request input'),
            '${_formatTokens(lastRequest)} Token',
          ),
          if (window is int && window > 0)
            _metric(
              context.agmaText('模型上下文上限', 'Model context limit'),
              '${_formatTokens(window)} Token',
            ),
        ],
        if (tokens is! Json && current is! Json && lastRequest is! int)
          Text(
            context.agmaText(
              '这个会话暂时没有用量记录。',
              'No usage records for this conversation.',
            ),
          ),
      ],
    );
  },
);

class _BalanceSheet extends StatelessWidget {
  const _BalanceSheet();

  @override
  Widget build(BuildContext context) {
    final unavailable = context.agmaText('未提供', 'Not provided');
    final theme = Theme.of(context);
    Widget cell(String text, {bool heading = false}) => Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: Text(
        text,
        style: heading
            ? theme.textTheme.labelMedium?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              )
            : theme.textTheme.bodyMedium,
      ),
    );

    return _MetricSheet(
      title: context.agmaText('DeepSeek 余额', 'DeepSeek balance'),
      children: [
        Text(
          context.agmaText('数据来源 · DSH ACP', 'Source · DSH ACP'),
          style: theme.textTheme.labelMedium,
        ),
        const SizedBox(height: 4),
        _metric(context.agmaText('充值余额', 'Paid balance'), unavailable),
        _metric(context.agmaText('赠金余额', 'Bonus balance'), unavailable),
        _metric(
          context.agmaText('今日账号 Token', 'Today\'s account tokens'),
          unavailable,
        ),
        const Divider(height: 24),
        Text(
          context.agmaText('今日扣费明细', 'Today\'s charges'),
          style: theme.textTheme.titleSmall,
        ),
        _metric(context.agmaText('模型费', 'Model cost'), unavailable),
        _metric(context.agmaText('工具费', 'Tool cost'), unavailable),
        Table(
          key: const ValueKey('dsh-acp-tool-billing'),
          columnWidths: const {
            0: FlexColumnWidth(1.3),
            1: FlexColumnWidth(1),
            2: FlexColumnWidth(1),
          },
          children: [
            TableRow(
              children: [
                cell(context.agmaText('工具', 'Tool'), heading: true),
                cell(
                  context.agmaText('计费次数', 'Billable requests'),
                  heading: true,
                ),
                cell(context.agmaText('金额', 'Amount'), heading: true),
              ],
            ),
            for (final tool in [
              context.agmaText('网页搜索', 'Web search'),
              context.agmaText('网页抓取', 'Fetch web page'),
            ])
              TableRow(
                children: [cell(tool), cell(unavailable), cell(unavailable)],
              ),
          ],
        ),
      ],
    );
  }
}

class _MetricSheet extends StatelessWidget {
  const _MetricSheet({required this.title, required this.children});

  final String title;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) => SafeArea(
    top: false,
    child: ConstrainedBox(
      constraints: BoxConstraints(
        maxHeight: MediaQuery.sizeOf(context).height * .72,
      ),
      child: ListView(
        shrinkWrap: true,
        padding: const EdgeInsets.fromLTRB(24, 0, 24, 20),
        children: [
          Text(title, style: Theme.of(context).textTheme.titleLarge),
          const SizedBox(height: 16),
          ...children,
        ],
      ),
    ),
  );
}

Widget _metric(String label, String value) => Padding(
  padding: const EdgeInsets.symmetric(vertical: 10),
  child: Row(
    children: [
      Expanded(child: Text(label)),
      Flexible(child: Text(value, textAlign: TextAlign.end)),
    ],
  ),
);

String _groupCount(int count) => count.toString().replaceAllMapped(
  RegExp(r'\B(?=(\d{3})+(?!\d))'),
  (_) => ',',
);

String _formatTokens(int count) {
  const suffixes = ['', 'k', 'M', 'B', 'T', 'P'];
  var unit = 0;
  var scale = 1;
  while (unit < suffixes.length - 1 && count ~/ scale >= 10000) {
    unit++;
    scale *= 1000;
  }
  if (scale == 1) return _groupCount(count);
  final whole = _groupCount(count ~/ scale);
  final fraction = (count % scale ~/ (scale ~/ 1000))
      .toString()
      .padLeft(3, '0')
      .replaceFirst(RegExp(r'0+$'), '');
  final suffix = suffixes[unit];
  return fraction.isEmpty ? '$whole$suffix' : '$whole.$fraction$suffix';
}
