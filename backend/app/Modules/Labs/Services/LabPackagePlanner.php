<?php

namespace App\Modules\Labs\Services;

use App\Models\Lab;
use App\Modules\Content\Packages\PackagePlan;

/**
 * Plans a `lab` content package (D81) without writing anything. A lab package is one whole document:
 * the lab's slug and the fields of its definition (D74). Fields the package leaves out keep the
 * working copy's values, so a package can change one part of an existing lab. The result is
 * validated by the one LabDefinitionValidator with the replay of every solution and decoy, so
 * nothing lands in a draft that an admin's own save and publish would refuse. Imports are drafts,
 * never live (ImportPackage writes them).
 */
final class LabPackagePlanner
{
    public function __construct(
        private readonly LabWorkingCopy $copies,
        private readonly LabDefinitionValidator $validator,
    ) {}

    /** Adds the package's lab to the plan: its errors keyed `document.<path>`, warnings and the fields it changes. */
    public function plan(array $envelope, PackagePlan $plan): void
    {
        $doc = $envelope['document'] ?? null;
        if (! is_array($doc) || ($doc !== [] && array_is_list($doc))) {
            $plan->error('document', 'Expected an object: the lab\'s "slug" and the fields of its definition.');

            return;
        }
        $slug = $doc['slug'] ?? null;
        if (! is_string($slug) || ! preg_match('/^[a-z0-9]+(-[a-z0-9]+)*$/', $slug) || strlen($slug) > 120) {
            $plan->error('document.slug', 'Name the lab by a slug: lowercase words joined by hyphens.');

            return;
        }
        foreach (array_diff(array_keys($doc), ['slug', ...LabDefinition::FIELDS]) as $key) {
            $plan->error('document.'.$key, 'Unknown field. A lab has: '.implode(', ', LabDefinition::FIELDS).'.');
        }

        $lab = Lab::query()->with(['draft', 'domain:id,slug', 'lesson:id,slug'])->where('slug', $slug)->first();
        $current = $lab ? $this->copies->current($lab) : null;
        $input = array_merge($current ?? [], array_intersect_key($doc, array_flip(LabDefinition::FIELDS)));
        $def = LabDefinition::normalize($input);

        $report = $this->validator->check($def, replay: true);
        foreach ($report['errors'] as $path => $messages) {
            foreach ($messages as $message) {
                $plan->error("document.{$path}", $message);
            }
        }
        foreach ($report['warnings'] as $path => $messages) {
            foreach ($messages as $message) {
                $plan->warn("document.{$path}", $message);
            }
        }

        $fingerprint = $current ? LabDefinition::fingerprint($current) : null;
        $given = $envelope['base']['lab_fingerprint'] ?? null;
        if (is_string($given) && $fingerprint !== null && $given !== $fingerprint) {
            $plan->warn('base', 'This lab was generated against an older version of "'.$slug.'": it changed since it was exported. Check the preview carefully.');
        }

        $valid = $report['errors'] === [] && $plan->valid();
        $plan->documents[] = [
            'type' => 'lab',
            'slug' => $slug,
            'title' => is_string($def['title'] ?? null) ? $def['title'] : $slug,
            'id' => $lab?->id,
            'is_new' => $lab === null,
            'chapter' => null,
            'lock_version' => $lab ? ($lab->draft?->lock_version ?? 0) : 0,
            'fingerprint' => $fingerprint,
            'snapshot' => $valid ? $def : null,
            'changes' => [],
            'fields' => $this->fields($current, $def),
            // A published lab whose scenario changes restarts attempts in progress when this draft is published (D75).
            'breaking' => $lab !== null && $lab->status === 'published' && LabDefinition::breakingKey($def) !== LabDefinition::breakingKey(LabDefinition::fromLab($lab)),
            'model' => $lab,
        ];
    }

    /**
     * The fields the package sets or changes, by name only: the scenario and the solutions hold answers.
     *
     * @param  ?array<string, mixed>  $current
     * @param  array<string, mixed>  $def
     * @return list<array{field: string, change: string}>
     */
    private function fields(?array $current, array $def): array
    {
        $out = [];
        foreach (LabDefinition::FIELDS as $field) {
            $was = $current[$field] ?? null;
            $now = $def[$field] ?? null;
            if ($current === null ? $now !== null : LabDefinition::fingerprint([$field => $was]) !== LabDefinition::fingerprint([$field => $now])) {
                $out[] = ['field' => $field, 'change' => $current === null ? 'added' : 'changed'];
            }
        }

        return $out;
    }
}
