import 'dart:convert';

import 'model_picker.dart' as shared;

class ModelPicker extends shared.ModelPicker {
  const ModelPicker({
    super.key,
    required super.load,
    required super.selected,
    required super.onChanged,
    super.current,
    super.creating,
    super.alignment,
    super.compact,
    super.steering,
    bool harness = false,
  }) : super(
         naturalWidth: harness,
         formatModel: harness ? _routeModel : null,
         defaultLabel: harness
             ? ('跟随 DSH 默认设置', 'Use DSH default')
             : ('跟随 Codex 默认设置', 'Use Codex default'),
       );

  static String _routeModel(String value) {
    if (value.startsWith('[')) {
      try {
        if (jsonDecode(value) case [String _, final String model]) return model;
      } on FormatException {
        return value;
      }
    }
    return value;
  }
}
