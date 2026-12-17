const _images = {'png', 'jpg', 'jpeg', 'gif', 'webp', 'bmp'};
const _videos = {'mp4', 'mov', 'm4v', 'webm'};
const _textFiles = {
  'txt',
  'md',
  'markdown',
  'csv',
  'tsv',
  'json',
  'log',
  'yaml',
  'yml',
  'xml',
  'html',
  'ini',
  'toml',
  'dart',
  'go',
  'py',
  'js',
  'ts',
  'jsx',
  'tsx',
  'css',
  'scss',
  'sh',
  'kt',
  'kts',
  'swift',
  'java',
  'rs',
  'c',
  'h',
  'cpp',
  'sql',
};
const _documents = {'pdf', 'doc', 'docx', 'xls', 'xlsx', 'ppt', 'pptx', 'zip'};

String fileExtension(String name) => name.split('.').last.toLowerCase();
bool isImageFile(String name) => _images.contains(fileExtension(name));
bool isVideoFile(String name) => _videos.contains(fileExtension(name));
bool isTextFile(String name) => _textFiles.contains(fileExtension(name));

bool _hasFileExtension(String path) {
  final extension = fileExtension(path);
  return _images.contains(extension) ||
      _videos.contains(extension) ||
      _textFiles.contains(extension) ||
      _documents.contains(extension);
}

final _sourceLocation = RegExp(
  r'(?::[0-9]+(?::[0-9]+)?|#L[0-9]+(?:-L?[0-9]+)?)$',
);
final _windowsPath = RegExp(r'^[a-zA-Z]:[/\\]');

Uri? messageFileUri(String link, {bool image = false}) {
  final original = Uri.tryParse(link);
  if (original?.scheme == 'https') {
    return original!.host.isNotEmpty &&
            original.userInfo.isEmpty &&
            (image || _hasFileExtension(original.path))
        ? original
        : null;
  }
  var path = link.replaceFirst(_sourceLocation, '');
  if (_windowsPath.hasMatch(path)) {
    path = 'file:///${path.replaceAll('\\', '/')}';
  }
  final uri = Uri.tryParse(path);
  if (uri == null ||
      uri.path.isEmpty ||
      uri.hasQuery ||
      uri.hasFragment ||
      uri.userInfo.isNotEmpty) {
    return null;
  }
  if (uri.scheme == 'file' || uri.scheme == 'sandbox') {
    final localHost =
        uri.host.isEmpty || (uri.scheme == 'file' && uri.host == 'localhost');
    return localHost && uri.path.startsWith('/')
        ? uri.replace(scheme: 'file', host: '')
        : null;
  }
  if (uri.scheme.isNotEmpty || uri.hasAuthority || path.startsWith('//')) {
    return null;
  }
  return image || uri.path.startsWith('/') || _hasFileExtension(uri.path)
      ? uri
      : null;
}
