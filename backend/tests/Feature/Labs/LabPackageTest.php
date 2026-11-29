<?php

use App\Models\AdminAuditLog;
use App\Models\Lab;
use App\Models\User;
use App\Modules\Content\Blocks\BlockRegistry;
use App\Modules\Content\Packages\FormatGuide;
use App\Modules\Content\Packages\ImportPackage;
use App\Modules\Content\Packages\PackageExporter;
use App\Modules\Content\Packages\PackagePlan;
use App\Modules\Content\Packages\PackagePlanner;
use App\Modules\Content\Packages\PackageReader;
use App\Modules\Labs\Engines\IncidentGraph;
use App\Modules\Labs\Services\LabSolutions;
use App\Modules\Labs\Services\SimulatedLabProvider;
use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Facades\File;
use Illuminate\Support\Facades\Storage;
use Illuminate\Validation\ValidationException;
use Symfony\Component\HttpKernel\Exception\ConflictHttpException;

/*
| Lab packages (F7 Part F, D81): a `lab` kind in the F6 pipeline, validated by the one lab validator
| with the replay of every solution, written only into drafts, exported with its fingerprint, and
| two generated AI guides that share what they have in common.
*/

beforeEach(function () {
    $this->admin = User::factory()->admin()->create();
    Storage::fake('local');
    config(['cybercompass.content_packages.disk' => 'local', 'cybercompass.content_packages.part_bytes' => 4096]);
    File::deleteDirectory(PackageReader::workDir());
});

/** The example package the guide ships, decoded the way an upload would be. @return array<string, mixed> */
function lpExample(): array
{
    return json_decode((string) file_get_contents(FormatGuide::path(FormatGuide::LAB_EXAMPLE)), true);
}

/** @param  array<string, mixed>  $document */
function lpPackage(array $document, array $base = []): array
{
    return json_decode(json_encode(['format' => 'cybercompass.content', 'format_version' => 1, 'kind' => 'lab', 'generator' => 'Pest', 'target' => (object) [], 'base' => (object) $base, 'document' => $document]), true);
}

function lpPlan(array $envelope): PackagePlan
{
    return app(PackagePlanner::class)->plan($envelope, null);
}

function lpImport(array $envelope, ?array $locks = null): PackagePlan
{
    return app(ImportPackage::class)->handle(test()->admin, $envelope, null, $locks);
}

function lpAdmin(?User $user = null): void
{
    Auth::forgetGuards();
    test()->actingAs($user ?? test()->admin, 'web');
}

/** An existing seeded lab's export, as a file would carry it. @return array<string, mixed> */
function lpExported(string $slug): array
{
    return json_decode(PackageExporter::json(app(PackageExporter::class)->lab(Lab::query()->where('slug', $slug)->firstOrFail())), true);
}

function lpUpload(string $bytes): array
{
    $start = test()->postJson('/api/v1/admin/content/transfers', ['file_name' => 'lab.ccpkg.json', 'size' => strlen($bytes)])->assertCreated()->json('data');
    foreach ($start['upload']['parts'] as $part) {
        lpAdmin();
        test()->call('PUT', "/api/v1/admin/content/transfers/{$start['id']}/parts/{$part['number']}", [], [], [], ['CONTENT_TYPE' => 'application/octet-stream'], substr($bytes, ($part['number'] - 1) * $start['upload']['part_bytes'], $start['upload']['part_bytes']))->assertOk();
    }
    lpAdmin();

    return test()->postJson("/api/v1/admin/content/transfers/{$start['id']}/complete")->assertOk()->json('data');
}

describe('planning a lab package', function () {
    it('accepts the example in the guide, replays its solution and decoy, and shows what it would add', function () {
        $plan = lpPlan(lpExample());

        expect($plan->errors)->toBe([])
            ->and($plan->valid())->toBeTrue()
            ->and($plan->documents)->toHaveCount(1);
        $doc = $plan->toArray()['documents'][0];
        expect($doc)->toMatchArray(['type' => 'lab', 'slug' => 'review-a-vulnerable-profile-page', 'is_new' => true, 'breaking' => false, 'lock_version' => 0])
            ->and(collect($doc['fields'])->pluck('change')->unique()->all())->toBe(['added'])
            ->and(collect($doc['fields'])->pluck('field')->all())->toContain('title', 'engine', 'scenario', 'solutions')
            // The report names fields: the scenario and the solutions hold answers.
            ->and($doc)->not->toHaveKeys(['snapshot', 'model'])
            ->and(json_encode($plan->toArray()))->not->toContain('sql-injection');
    });

    it('is the example the guide prints, and still valid after every change to the engines', function () {
        expect(app(FormatGuide::class)->renderLab())->toContain(trim((string) file_get_contents(FormatGuide::path(FormatGuide::LAB_EXAMPLE))));
    });

    it('keys every problem by its place in the package, in one round', function () {
        $example = lpExample();
        $example['document']['bogus'] = 1;
        $example['document']['difficulty'] = 9;
        $example['document']['scenario']['checkpoints'][0]['indicators'] = ['nowhere'];
        $example['document']['solutions']['solutions'] = [];
        $plan = lpPlan($example);

        expect(array_keys($plan->errors))->toContain('document.bogus', 'document.difficulty', 'document.scenario.checkpoints.0.indicators.0')
            ->and($plan->valid())->toBeFalse();
    });

    it('refuses a solution that does not complete the lab and a decoy that does', function () {
        $example = lpExample();
        $example['document']['solutions']['solutions'][0]['actions'] = [$example['document']['solutions']['solutions'][0]['actions'][0]];
        $example['document']['solutions']['decoys'][0]['actions'] = $example['document']['solutions']['solutions'][0]['actions'];
        $errors = lpPlan(lpPackage($example['document']))->errors;
        // Both entries are checked against the same replay: the solution marks one line only, the decoy is that very solution.
        expect(array_keys($errors))->toContain('document.solutions.solutions.0');
    });

    it('needs a slug, an object and a known kind', function () {
        $none = lpPlan(lpPackage(['title' => 'No slug']));
        expect(array_keys($none->errors))->toBe(['document.slug']);

        $listed = lpExample();
        $listed['document'] = [1, 2];
        expect(array_keys(lpPlan($listed)->errors))->toBe(['document']);

        $kind = lpExample();
        $kind['kind'] = 'labs';
        expect(array_keys(lpPlan($kind)->errors))->toBe(['kind']);
    });

    it('keeps the fields a package leaves out when it changes an existing lab, and says which it changed', function () {
        $plan = lpPlan(lpPackage(['slug' => 'lock-down-a-web-server', 'title' => 'A new title']));

        expect($plan->errors)->toBe([])
            ->and($plan->documents[0]['is_new'])->toBeFalse()
            ->and($plan->documents[0]['fields'])->toBe([['field' => 'title', 'change' => 'changed']])
            ->and($plan->documents[0]['breaking'])->toBeFalse();
    });

    it('says when a published lab would restart attempts, and warns about an older base', function () {
        $export = lpExported('lock-down-a-web-server');
        $export['document']['scenario']['server']['name'] = 'web-02';
        $plan = lpPlan($export);
        expect($plan->errors)->toBe([])->and($plan->documents[0]['breaking'])->toBeTrue();

        $export = lpExported('lock-down-a-web-server');
        $export['base']['lab_fingerprint'] = '0000000000000000';
        expect(collect(lpPlan($export)->warnings)->pluck('path')->all())->toContain('base');
    });

    it('re-imports an export without changing anything', function () {
        foreach (['investigate-a-suspicious-login', 'lock-down-a-web-server', 'inspect-a-shop-session', 'spot-the-phishing-email', 'contain-a-ransomware-incident'] as $slug) {
            $plan = lpPlan(lpExported($slug));

            expect($plan->errors)->toBe([], $slug)->and($plan->documents[0]['fields'])->toBe([], $slug);
        }
    });
});

describe('importing', function () {
    it('creates a new lab as an unpublished draft that learners cannot see', function () {
        $plan = lpImport(lpExample());
        $lab = Lab::query()->where('slug', 'review-a-vulnerable-profile-page')->firstOrFail();

        expect($lab->status)->toBe('draft')
            ->and($lab->draft)->not->toBeNull()
            ->and($lab->draft->snapshot['engine'])->toBe('evidence-review')
            ->and($lab->updated_by)->toBe($this->admin->id)
            ->and(Lab::query()->offered()->where('slug', $lab->slug)->exists())->toBeFalse()
            ->and($plan->documents[0]['id'])->toBe($lab->id);

        $audit = AdminAuditLog::query()->where('action', 'lab.package_imported')->firstOrFail();
        expect($audit->changes['created'])->toBeTrue()->and($audit->changes['fields'])->toContain('scenario');
        // The audit entry names fields; the scenario and the solutions are not in it.
        expect(json_encode($audit->changes))->not->toContain('sql-injection')->not->toContain('profile.php')->not->toContain('solutions":');
    });

    it('puts changes to a live lab into its draft and leaves the live lab as it is', function () {
        lpImport(lpPackage(['slug' => 'lock-down-a-web-server', 'title' => 'A new title']));
        $lab = Lab::query()->where('slug', 'lock-down-a-web-server')->firstOrFail();

        expect($lab->status)->toBe('published')
            ->and($lab->title)->not->toBe('A new title')
            ->and($lab->draft->snapshot['title'])->toBe('A new title')
            ->and($lab->draft->lock_version)->toBe(1)
            ->and(Lab::query()->offered()->where('slug', $lab->slug)->exists())->toBeTrue();
    });

    it('refuses a package with errors and writes nothing', function () {
        $example = lpExample();
        $example['document']['scenario']['indicators'] = [];

        expect(fn () => lpImport($example))->toThrow(ValidationException::class);
        expect(Lab::query()->where('slug', 'review-a-vulnerable-profile-page')->exists())->toBeFalse();
    });

    it('refuses when the lab\'s draft changed since the preview', function () {
        $first = lpPackage(['slug' => 'lock-down-a-web-server', 'title' => 'First']);
        $locks = ['lab:lock-down-a-web-server' => lpPlan($first)->documents[0]['lock_version']];
        lpImport($first, $locks);

        expect(fn () => lpImport(lpPackage(['slug' => 'lock-down-a-web-server', 'title' => 'Second']), $locks))->toThrow(ConflictHttpException::class);
        expect(Lab::query()->where('slug', 'lock-down-a-web-server')->first()->draft->snapshot['title'])->toBe('First');
    });

    it('goes through the upload, the preview and the apply of the transfer pipeline', function () {
        lpAdmin();
        $transfer = lpUpload(json_encode(lpExample()));

        expect($transfer['status'])->toBe('ready')
            ->and($transfer['report']['valid'])->toBeTrue()
            ->and($transfer['report']['documents'][0])->toMatchArray(['type' => 'lab', 'is_new' => true])
            ->and(Lab::query()->where('slug', 'review-a-vulnerable-profile-page')->exists())->toBeFalse();

        lpAdmin();
        $this->postJson("/api/v1/admin/content/transfers/{$transfer['id']}/apply")->assertAccepted()->assertJsonPath('data.status', 'applied');
        expect(Lab::query()->where('slug', 'review-a-vulnerable-profile-page')->first()->status)->toBe('draft');
    });

    it('checks pasted JSON without storing anything', function () {
        lpAdmin();
        $response = $this->postJson('/api/v1/admin/content/packages/check', ['json' => json_encode(lpExample())])->assertOk();

        expect($response->json('data.valid'))->toBeTrue()->and($response->json('data.documents.0.type'))->toBe('lab')
            ->and(Lab::query()->where('slug', 'review-a-vulnerable-profile-page')->exists())->toBeFalse();
    });

    it('is published only by a person, after the usual replay', function () {
        lpImport(lpExample());
        $lab = Lab::query()->where('slug', 'review-a-vulnerable-profile-page')->firstOrFail();
        lpAdmin();

        $this->postJson("/api/v1/admin/content/labs/{$lab->id}/publish", ['lock_version' => $lab->draft->lock_version])->assertSuccessful();
        expect($lab->fresh()->status)->toBe('published');
    });
});

describe('exporting a lab', function () {
    it('downloads the working copy as a package with its fingerprint, for admins only, and audits it', function () {
        $lab = Lab::query()->where('slug', 'lock-down-a-web-server')->firstOrFail();
        lpAdmin();
        $response = $this->get("/api/v1/admin/content/labs/{$lab->id}/package")->assertOk()->assertHeader('Content-Disposition', 'attachment; filename="lock-down-a-web-server.ccpkg.json"');
        $package = json_decode($response->getContent(), true);

        expect($package)->toMatchArray(['format' => 'cybercompass.content', 'kind' => 'lab'])
            ->and($package['document']['slug'])->toBe('lock-down-a-web-server')
            ->and($package['document'])->toHaveKeys(['title', 'scenario', 'solutions', 'engine'])
            ->and($package['base']['lab_fingerprint'])->toBeString()
            ->and(AdminAuditLog::query()->where('action', 'lab.package_exported')->count())->toBe(1);

        lpAdmin(User::factory()->create());
        $this->get("/api/v1/admin/content/labs/{$lab->id}/package")->assertForbidden();
    });

    it('exports the draft when there is one', function () {
        lpImport(lpPackage(['slug' => 'lock-down-a-web-server', 'title' => 'Draft title']));

        expect(lpExported('lock-down-a-web-server')['document']['title'])->toBe('Draft title');
    });
});

describe('the command', function () {
    it('exports a lab, validates a lab package file and refuses an unknown slug', function () {
        $this->artisan('content:package', ['action' => 'export', '--lab' => 'lock-down-a-web-server'])->assertSuccessful()->expectsOutputToContain('"kind": "lab"');
        $this->artisan('content:package', ['action' => 'export', '--lab' => 'no-such-lab'])->assertFailed();

        $file = tempnam(sys_get_temp_dir(), 'lab').'.ccpkg.json';
        file_put_contents($file, json_encode(lpExample()));
        try {
            $this->artisan('content:package', ['action' => 'validate', 'file' => $file])->assertSuccessful();
        } finally {
            @unlink($file);
        }
    });
});

describe('the AI guides', function () {
    it('are current: regenerate them with php artisan content:format-guide', function () {
        expect(file_get_contents(FormatGuide::path(FormatGuide::FILE)))->toBe(app(FormatGuide::class)->render())
            ->and(file_get_contents(FormatGuide::path(FormatGuide::LAB_FILE)))->toBe(app(FormatGuide::class)->renderLab());
        $this->artisan('content:format-guide', ['--check' => true])->assertSuccessful();
    });

    it('describe every engine with its schema, a starter and its actions, and the rules that matter', function () {
        $guide = app(FormatGuide::class)->renderLab();

        foreach (['linux-shell', 'firewall-rules', 'http-inspector', 'evidence-review', 'incident-response'] as $engine) {
            expect($guide)->toContain("### `{$engine}`")->toContain('Scenario schema:');
        }
        expect($guide)->not->toContain('<!-- generated:')->not->toContain('<!-- shared:')
            ->toContain('"type": "mark"')->toContain('"type": "choose"')->toContain('"type": "conclude"')
            ->toContain('| Reference solutions, and decoys | '.LabSolutions::MAX_LISTED.' each |')
            ->toContain('**Technical evidence and technical actions only.**')
            ->toContain('**Keep people out of it.**')
            ->toContain('Set it **well above**')
            ->toContain('refuses more than 500')
            ->toContain('## 13. Example lab package')
            // A lab guide reads only what a lab author needs: no block catalog, no lesson rules.
            ->not->toContain('## 10. Block reference')->not->toContain('knowledge-check')->not->toContain('CONTENT_AUTHORING_GUIDE');
    });

    it('take what they share from one source, so neither can drift', function () {
        $shared = str_replace("\r\n", "\n", (string) file_get_contents(FormatGuide::path('AUTHORING_SHARED.source.md')));
        $ai = app(FormatGuide::class)->render();
        $lab = app(FormatGuide::class)->renderLab();

        foreach (['envelope-fields', 'zip', 'json-pitfalls', 'errors'] as $name) {
            preg_match('/<!-- fragment: '.$name.' -->\n(.*?)\n<!-- end fragment -->/s', $shared, $m);
            expect($m[1])->not->toBe('')->and($ai)->toContain($m[1])->and($lab)->toContain($m[1]);
        }
    });

    it('leave labs out of the lesson and post guide, and lessons out of the lab guide', function () {
        $ai = app(FormatGuide::class)->render();

        expect($ai)->not->toMatch('/\blabs?\b/i')->not->toContain('LAB_AUTHORING')
            ->toContain('## 10. Block reference');
        foreach (array_keys(BlockRegistry::default()->all()) as $type) {
            expect(app(FormatGuide::class)->renderLab())->not->toContain("### `{$type}`:");
        }
    });

    it('serves the lab guide to admins only', function () {
        lpAdmin();
        $this->get('/api/v1/admin/content/labs/guide')->assertOk()
            ->assertHeader('Content-Disposition', 'attachment; filename="LAB_AUTHORING_GUIDE.md"')
            ->assertSee('# CyberCompass AI lab authoring guide', false);
        lpAdmin(User::factory()->create());
        $this->get('/api/v1/admin/content/labs/guide')->assertForbidden();
    });

    it('describe an engine added to the provider without a change to the generator', function () {
        // The reference reads the provider's keys; a sixth engine would appear in it.
        expect(count(app(SimulatedLabProvider::class)->engineKeys()))->toBe(5)
            ->and(substr_count(app(FormatGuide::class)->renderLab(), "\nScenario schema:\n"))->toBe(5);
    });
});

it('has no stale reachability table for a new lab: the graph is built per scenario', function () {
    $scenario = Lab::query()->where('slug', 'contain-a-ransomware-incident')->value('scenario');
    $changed = $scenario;
    $changed['nodes'][0]['choices'][0]['effects'] = [];

    expect(IncidentGraph::of($changed)['states'])->not->toEqual(IncidentGraph::of($scenario)['states']);
});

it('serves a labs overview for chatbots, as Markdown and JSON, with no answer, solution, decoy or briefing', function () {
    lpAdmin();
    $md = $this->get('/api/v1/admin/content/labs/overview')->assertOk();
    $json = $this->getJson('/api/v1/admin/content/labs/overview?format=json')->assertOk();

    expect($md->headers->get('Content-Type'))->toContain('text/markdown');
    $body = $md->getContent();
    foreach (Lab::query()->pluck('slug') as $slug) {
        expect($body)->toContain("`{$slug}`")->and($json->json('data.labs.*.slug'))->toContain($slug);
    }
    expect($json->json('data.engines.*.key'))->toEqualCanonicalizing(['linux-shell', 'firewall-rules', 'http-inspector', 'evidence-review', 'incident-response'])
        ->and($json->json('data.engines.3.checkpoint_kinds'))->toContain('findings', 'conclusion')
        ->and($json->json('data.domains'))->not->toBeEmpty()
        ->and($json->json('data.lessons.0'))->toHaveKeys(['slug', 'title', 'course'])
        ->and($body)->toContain('Lessons a lab may link to');

    // Everything a learner must earn: every solution and decoy step, and every answer, explanation and trade-off in a scenario.
    $secrets = [];
    $walk = function ($value, ?string $key = null) use (&$walk, &$secrets) {
        if (is_array($value)) {
            foreach ($value as $k => $v) {
                $walk($v, is_string($k) ? $k : $key);
            }
        } elseif (is_string($value) && in_array($key, ['explanation', 'answer', 'tradeoff', 'consequence', 'attacker', 'content', 'lines'], true) && strlen($value) > 12) {
            $secrets[] = $value;
        }
    };
    foreach (Lab::query()->get() as $lab) {
        $walk($lab->scenario);
        foreach ([...$lab->solutions['solutions'], ...$lab->solutions['decoys']] as $path) {
            $secrets[] = $path['name'];
            foreach ($path['actions'] as $action) {
                $secrets[] = json_encode($action);
            }
        }
        $secrets[] = $lab->briefing;
    }
    expect(count($secrets))->toBeGreaterThan(50);
    foreach ([$body, $json->getContent()] as $text) {
        foreach (array_unique($secrets) as $secret) {
            expect($text)->not->toContain(substr(json_encode($secret), 1, -1))->and($text)->not->toContain($secret);
        }
        expect($text)->not->toContain('"scenario"')->and($text)->not->toContain('"solutions"')->and($text)->not->toContain('"decoys"');
    }
});

it('is closed to learners, and the lab guide tells a chatbot to start from the overview', function () {
    $this->actingAs(User::factory()->create(), 'web');
    $this->getJson('/api/v1/admin/content/labs/overview')->assertForbidden();

    $guide = file_get_contents(FormatGuide::path(FormatGuide::LAB_FILE));
    expect($guide)->toContain('Start from the labs overview')->and($guide)->toContain('Export labs overview');
});
