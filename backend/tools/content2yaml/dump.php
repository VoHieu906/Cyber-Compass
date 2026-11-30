<?php

// One-off (F8 Phase 1): prints every PHP content file of the Laravel reference as JSON, so the Go
// converter can write the YAML files. Run inside the reference api container, reading from stdin:
//   docker compose -p cybercompass-php exec -T api php < backend/tools/content2yaml/dump.php > content.json
// Output: {"<path relative to database/seeders/content>": <the file's value>, ...}. Key order is
// kept (json_encode follows PHP's insertion order) and 2.0 stays 2.0 (PRESERVE_ZERO_FRACTION).

$root = '/var/www/html/database/seeders/content';
$files = new RecursiveIteratorIterator(new RecursiveDirectoryIterator($root, FilesystemIterator::SKIP_DOTS));
$out = [];
foreach ($files as $file) {
    if ($file->getExtension() !== 'php') {
        continue;
    }
    $relative = substr($file->getPathname(), strlen($root) + 1);
    $out[$relative] = (static fn (string $path) => require $path)($file->getPathname());
}
ksort($out);
echo json_encode($out, JSON_PRESERVE_ZERO_FRACTION | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_THROW_ON_ERROR);
