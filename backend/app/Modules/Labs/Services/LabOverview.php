<?php

namespace App\Modules\Labs\Services;

use App\Models\Domain;
use App\Models\Lab;
use App\Models\Lesson;

/**
 * What a chatbot needs before it writes a lab (D81): the labs that exist, the engines and checkpoint
 * kinds, the domains and the lessons a lab may link to. Never an answer: no scenario, no solution, no
 * decoy, no briefing. Each lab is read from its working copy, so a draft's new title shows.
 */
final class LabOverview
{
    public function __construct(
        private readonly SimulatedLabProvider $engines,
        private readonly LabWorkingCopy $copies,
    ) {}

    /** @return array{labs: list<array<string, mixed>>, engines: list<array<string, mixed>>, domains: list<array<string, string>>, lessons: list<array<string, string>>} */
    public function build(): array
    {
        $labs = Lab::query()->with(['domain:id,slug', 'lesson:id,slug', 'draft'])->orderBy('position')->get()->map(function (Lab $lab) {
            $def = $this->copies->current($lab);

            return [
                'slug' => $lab->slug,
                'title' => $def['title'],
                'engine' => $def['engine'],
                'domain' => $def['domain'],
                'lesson' => $def['lesson'],
                'difficulty' => $def['difficulty'],
                'summary' => $def['summary'],
                'status' => $lab->is_archived ? 'archived' : $lab->status,
            ];
        })->all();

        return [
            'labs' => $labs,
            'engines' => array_map(fn (string $key) => [
                'key' => $key,
                'description' => $this->engines->engineFor($key)->description(),
                'checkpoint_kinds' => ['answer', 'conclusion', ...$this->engines->engineFor($key)->checkpointKinds()],
            ], $this->engines->engineKeys()),
            'domains' => Domain::query()->orderBy('name')->get(['slug', 'name'])->map(fn (Domain $d) => ['slug' => $d->slug, 'name' => $d->name])->all(),
            'lessons' => Lesson::query()->with('chapter.course:id,slug')->orderBy('id')->get(['id', 'slug', 'title', 'course_chapter_id'])
                ->map(fn (Lesson $l) => ['slug' => $l->slug, 'title' => $l->title, 'course' => $l->chapter->course->slug])->all(),
        ];
    }

    public function markdown(): string
    {
        $o = $this->build();
        $line = fn (array $cells) => '| '.implode(' | ', array_map(fn ($c) => str_replace(['|', "\n"], ['/', ' '], (string) ($c ?? '-')), $cells)).' |';
        $out = [
            '# CyberCompass labs overview',
            '',
            'Start here, then read LAB_AUTHORING_GUIDE.md. This lists what exists so a new lab does not repeat one, and the exact slugs a lab may use. It holds no answers.',
            '',
            '## Existing labs',
            '',
            '| Slug | Title | Engine | Domain | Lesson | Difficulty | Status | Summary |',
            '|---|---|---|---|---|---|---|---|',
            ...array_map(fn ($l) => $line(['`'.$l['slug'].'`', $l['title'], $l['engine'], $l['domain'], $l['lesson'], $l['difficulty'], $l['status'], $l['summary']]), $o['labs']),
            '',
            '## Engines and checkpoint kinds',
            '',
            ...array_map(fn ($e) => "- `{$e['key']}`: ".implode(', ', array_map(fn ($k) => "`{$k}`", $e['checkpoint_kinds'])).'. '.preg_replace('/\s+/', ' ', $e['description']), $o['engines']),
            '',
            '## Domains (`domain`)',
            '',
            ...array_map(fn ($d) => "- `{$d['slug']}`: {$d['name']}", $o['domains']),
            '',
            '## Lessons a lab may link to (`lesson`, or null)',
            '',
            '| Slug | Title | Course |',
            '|---|---|---|',
            ...array_map(fn ($l) => $line(['`'.$l['slug'].'`', $l['title'], $l['course']]), $o['lessons']),
            '',
        ];

        return implode("\n", $out);
    }
}
