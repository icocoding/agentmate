import 'package:flutter/material.dart';

import 'language.dart';
import 'overlays.dart';

class ExecutionPicker extends StatelessWidget {
  const ExecutionPicker({
    super.key,
    required this.value,
    required this.onChanged,
  });
  final String value;
  final ValueChanged<String>? onChanged;

  @override
  Widget build(BuildContext context) => Row(
    children: [
      Text(context.agmaText('执行端', 'Run on')),
      const SizedBox(width: 12),
      Expanded(
        child: SegmentedButton<String>(
          segments: const [
            ButtonSegment(value: 'desktop', label: Text('Desktop')),
            ButtonSegment(value: 'proxy', label: Text('Proxy')),
          ],
          selected: {value},
          onSelectionChanged: onChanged == null
              ? null
              : (selection) => onChanged!(selection.single),
        ),
      ),
    ],
  );
}

Future<String?> chooseExecutionHost(BuildContext context) =>
    showAgmaDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(context.agmaText('选择执行端', 'Run this message on')),
        content: Text(
          context.agmaText(
            '当前会话空闲。选择 Desktop 会在电脑上打开原会话。',
            'This conversation is idle. Desktop will open the original conversation on your computer.',
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context),
            child: Text(context.agmaText('取消', 'Cancel')),
          ),
          TextButton(
            onPressed: () => Navigator.pop(context, 'proxy'),
            child: const Text('Proxy'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, 'desktop'),
            child: const Text('Desktop'),
          ),
        ],
      ),
    );
