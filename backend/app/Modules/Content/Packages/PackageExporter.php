<?php

namespace App\Modules\Content\Packages;

use App\Enums\LessonStatus;
use App\Models\Course;
use App\Models\Lab;
use App\Models\Lesson;
use App\Models\Post;
use App\Modules\Blog\Services\PostWorkingCopy;
use App\Modules\Content\Services\ContentImporter;
use App\Modules\Content\Services\LessonWorkingCopy;
use App\Modules\Labs\Services\LabDefinition;
use App\Modules\Labs\Services\LabWorkingCopy;
use Illuminate\Validation\ValidationException;

/**
 * Writes a lesson or post as a package (D67) from its working copy, the version an import would
 * change: the whole document, or only some sections as `replace` operations named by key and
 * uuid. Images stay media UUIDs, which import back on the same installation.
 */
final class PackageExporter
{
    public function __construct(
        private readonly LessonWorkingCopy $lessonCopy,
        private readonly PostWorkingCopy $postCopy,
        private readonly LabWorkingCopy $labCopy,
    ) {}

    /** @param  ?list<string>  $keys  only these sections (keys or uuids), as replace operations */
    public function lesson(Lesson $lesson, ?array $keys = null): array
    {
        $copy = $this->lessonCopy->current($lesson->loadMissing('chapter.course'));
        $sections = self::sections($copy['sections']);
        $base = ['lesson_fingerprint' => Fingerprint::of($copy['sections'])];
        $target = ['course' => $lesson->chapter->course->slug, 'chapter' => $lesson->chapter->title];

        if ($keys !== null) {
            return self::envelope('lesson-sections', ['lesson' => $lesson->slug] + $target, $base, ['operations' => self::replaceOperations($sections, $keys)]);
        }

        $architecture = $copy['architecture'] ?? null;
        if ($architecture !== null) {
            $keyOf = array_column($sections, 'key', 'uuid');
            foreach ($architecture['nodes'] as &$node) {
                if (isset($node['section'], $keyOf[$node['section']])) {
                    $node['section'] = $keyOf[$node['section']];
                }
            }
            unset($node);
        }

        return self::envelope('lesson', $target, $base, ['document' => [
            'slug' => $copy['slug'],
            'title' => $copy['title'],
            'minutes' => $copy['estimated_minutes'],
            'summary' => $copy['summary'],
            'objectives' => $copy['objectives'],
            'takeaways' => $copy['key_takeaways'],
            'resources' => $copy['resources'],
            'sections' => self::withoutUuids($sections),
            ...($architecture !== null ? ['architecture' => $architecture] : []),
        ]]);
    }

    /** @param  ?list<string>  $keys */
    public function post(Post $post, ?array $keys = null): array
    {
        $copy = $this->postCopy->current($post);
        $sections = self::sections($copy['sections']);
        $base = ['post_fingerprint' => Fingerprint::of($copy['sections'])];

        if ($keys !== null) {
            return self::envelope('post-sections', ['post' => $post->slug], $base, ['operations' => self::replaceOperations($sections, $keys)]);
        }

        return self::envelope('post', [], $base, ['document' => [
            'slug' => $copy['slug'],
            'title' => $copy['title'],
            'summary' => $copy['summary'],
            'tags' => $copy['tags'],
            'cover' => $copy['cover'],
            'sections' => self::withoutUuids($sections),
        ]]);
    }

    /**
     * A lab's working copy as one whole document (D81): its slug and every field of its definition,
     * the scenario and the solutions included, because a package that leaves them out cannot be
     * checked or played. It holds answers: it is an admin download, never a learner one.
     */
    public function lab(Lab $lab): array
    {
        $def = $this->labCopy->current($lab);

        return self::envelope('lab', [], ['lab_fingerprint' => LabDefinition::fingerprint($def)], ['document' => ['slug' => $lab->slug, ...$def]]);
    }

    /** Every lesson of a course that is not archived, in course order, each with its chapter title. */
    public function course(Course $course): array
    {
        $lessons = Lesson::query()
            ->join('course_chapters', 'course_chapters.id', '=', 'lessons.course_chapter_id')
            ->where('course_chapters.course_id', $course->id)
            ->where('lessons.status', '!=', LessonStatus::Archived)
            ->orderBy('course_chapters.position')->orderBy('lessons.position')
            ->select('lessons.*')->with(['chapter.course', 'draft', 'sections', 'architecture'])->get();

        return self::envelope('course', ['course' => $course->slug], [], ['documents' => $lessons->map(fn (Lesson $lesson) => [
            'chapter' => $lesson->chapter->title,
            'document' => $this->lesson($lesson)['document'],
        ])->all()]);
    }

    public static function json(array $envelope): string
    {
        return json_encode($envelope, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE)."\n";
    }

    private static function envelope(string $kind, array $target, array $base, array $body): array
    {
        return [
            'format' => PackagePlanner::FORMAT,
            'format_version' => PackagePlanner::VERSION,
            'kind' => $kind,
            'generator' => 'CyberCompass export, '.now()->toDateString(),
            'target' => (object) $target,
            'base' => $base,
            ...$body,
        ];
    }

    /** Snapshot sections in the package shape, each with the key an operation would name it by. */
    private static function sections(array $sections): array
    {
        $keys = ContentImporter::sectionKeys($sections);

        return array_map(fn (array $s, string $key) => [
            'key' => $key,
            'uuid' => $s['uuid'],
            'type' => $s['type'],
            'heading' => $s['heading'],
            'payload' => $s['payload'],
            ...(! empty($s['sources']) ? ['sources' => $s['sources']] : []),
        ], $sections, $keys);
    }

    private static function withoutUuids(array $sections): array
    {
        return array_map(fn (array $s) => array_diff_key($s, ['uuid' => true]), $sections);
    }

    /** @param  list<string>  $names  section keys or uuids (the editor knows uuids, the overview both) */
    private static function replaceOperations(array $sections, array $names): array
    {
        $byName = array_column($sections, null, 'key') + array_column($sections, null, 'uuid');
        $missing = array_diff($names, array_keys($byName));
        if ($missing !== []) {
            throw ValidationException::withMessages(['sections' => ['No section has the key or uuid: '.implode(', ', $missing).'.']]);
        }

        return array_map(fn (string $name) => [
            'op' => 'replace',
            'key' => $byName[$name]['key'],
            'uuid' => $byName[$name]['uuid'],
            'section' => array_diff_key($byName[$name], ['uuid' => true]),
        ], array_values($names));
    }
}
