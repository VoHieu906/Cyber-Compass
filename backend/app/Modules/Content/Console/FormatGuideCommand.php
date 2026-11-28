<?php

namespace App\Modules\Content\Console;

use App\Modules\Content\Packages\FormatGuide;
use Illuminate\Console\Command;

/**
 * Writes the two AI guides in resources/content-format from their sources and the registries:
 * AI_AUTHORING_GUIDE.md from the block registry (D71) and LAB_AUTHORING_GUIDE.md from the engine
 * registry (D81). Run it after changing a source, a block schema, an engine or a fixture;
 * --check compares both and fails if either is out of date.
 */
final class FormatGuideCommand extends Command
{
    protected $signature = 'content:format-guide {--check : Fail if a committed guide is out of date instead of writing it}';

    protected $description = 'Generate the AI authoring guides for content packages (lessons and posts) and for labs';

    public function handle(FormatGuide $guide): int
    {
        $files = [FormatGuide::FILE => $guide->render(), FormatGuide::LAB_FILE => $guide->renderLab()];

        if ($this->option('check')) {
            $stale = array_keys(array_filter($files, fn (string $fresh, string $file) => @file_get_contents(FormatGuide::path($file)) !== $fresh, ARRAY_FILTER_USE_BOTH));
            if ($stale !== []) {
                $this->error(implode(' and ', $stale).' '.(count($stale) === 1 ? 'is' : 'are').' out of date: run php artisan content:format-guide.');

                return self::FAILURE;
            }
            $this->info('The AI authoring guides are current.');

            return self::SUCCESS;
        }

        foreach ($files as $file => $fresh) {
            $path = FormatGuide::path($file);
            if (@file_put_contents($path, $fresh) === false) {
                $this->error("Could not write {$path}. In the dev container, run as root: docker compose exec -u root api php artisan content:format-guide");

                return self::FAILURE;
            }
            $this->info("Wrote resources/content-format/{$file}.");
        }

        return self::SUCCESS;
    }
}
