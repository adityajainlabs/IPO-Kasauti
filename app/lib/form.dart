import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import 'state.dart';
import 'theme.dart';

/// Form ke chhote hisse: label + field + galti, PAN jaisa UPPERCASE formatter.

InputDecoration fieldDeco(Pal p, String hint, {bool error = false}) => InputDecoration(
  hintText: hint,
  hintStyle: Fonts.body(weight: FontWeight.w500, color: p.mut),
  filled: true,
  fillColor: p.surf2,
  isDense: true,
  contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
  counterText: '',
  enabledBorder: OutlineInputBorder(
    borderRadius: BorderRadius.circular(6),
    borderSide: BorderSide(color: error ? p.neg : p.line),
  ),
  focusedBorder: OutlineInputBorder(
    borderRadius: BorderRadius.circular(6),
    borderSide: BorderSide(color: error ? p.neg : p.acc, width: 1.2),
  ),
);

/// Sirf A-Z aur 0-9, bade akshar, [max] tak.
class UpperAlnum extends TextInputFormatter {
  UpperAlnum(this.max);
  final int max;

  @override
  TextEditingValue formatEditUpdate(TextEditingValue oldValue, TextEditingValue newValue) {
    final t = newValue.text.toUpperCase().replaceAll(RegExp('[^A-Z0-9]'), '');
    final clipped = t.length > max ? t.substring(0, max) : t;
    return TextEditingValue(
      text: clipped,
      selection: TextSelection.collapsed(offset: clipped.length),
    );
  }
}

/// Label, field, aur neeche hint ya laal galti.
class LabeledField extends StatelessWidget {
  const LabeledField({
    super.key,
    required this.label,
    required this.controller,
    this.hint = '',
    this.help,
    this.error,
    this.keyboard,
    this.formatters,
    this.maxLength,
    this.mono = false,
    this.onChanged,
  });
  final String label, hint;
  final String? help, error;
  final TextEditingController controller;
  final TextInputType? keyboard;
  final List<TextInputFormatter>? formatters;
  final int? maxLength;
  final bool mono;
  final ValueChanged<String>? onChanged;

  @override
  Widget build(BuildContext context) {
    final p = App.of(context).pal;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          label,
          style: Fonts.body(size: 12, weight: FontWeight.w600, color: p.mut),
        ),
        const SizedBox(height: 6),
        TextField(
          controller: controller,
          autocorrect: false,
          enableSuggestions: false,
          keyboardType: keyboard,
          textInputAction: TextInputAction.next,
          onTapOutside: (_) => FocusManager.instance.primaryFocus?.unfocus(),
          inputFormatters: formatters,
          maxLength: maxLength,
          cursorColor: p.acc,
          onChanged: onChanged,
          style: Fonts.body(weight: mono ? FontWeight.w600 : FontWeight.w500, spacing: mono ? 1.2 : null, color: p.tx),
          decoration: fieldDeco(p, hint, error: error != null),
        ),
        if (error != null || help != null) ...[
          const SizedBox(height: 4),
          Text(
            error ?? help!,
            style: Fonts.body(size: 12, weight: error != null ? FontWeight.w500 : FontWeight.w400, color: error != null ? p.neg : p.mut),
          ),
        ],
      ],
    );
  }
}
