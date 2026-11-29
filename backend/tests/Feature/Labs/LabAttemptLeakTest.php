<?php

use App\Models\Lab;
use App\Models\LabAttempt;
use App\Models\User;

/*
| An attempt's `state` and `debrief` hold answers and the reasoning behind them (D80). The model
| hides both, and no endpoint outside the lab routes may return them (F7 Part F fix).
*/

const LEAK_MARK = 'LEAKMARK-7f3a';

function leakAttempt(User $user): LabAttempt
{
    return LabAttempt::query()->create([
        'user_id' => $user->id,
        'lab_id' => Lab::query()->where('slug', 'spot-the-phishing-email')->value('id'),
        'state' => ['marks' => [LEAK_MARK.'-state'], 'tries' => ['verdict' => 2]],
        'checkpoints_passed' => ['mark-evidence'],
        'completed_at' => now(),
        'debrief' => ['indicators' => [['id' => 'x', 'explanation' => LEAK_MARK.'-debrief']], 'final' => LEAK_MARK.'-final'],
    ]);
}

it('does not serialize the state or the debrief with the model', function () {
    $attempt = leakAttempt(User::factory()->create());

    expect(array_keys($attempt->toArray()))->not->toContain('state', 'debrief')
        ->and($attempt->toJson())->not->toContain(LEAK_MARK)
        // The presenter reads them through the attributes, which Hidden does not touch.
        ->and($attempt->state['marks'][0])->toContain(LEAK_MARK)
        ->and($attempt->debrief['final'])->toContain(LEAK_MARK);
});

it('keeps them out of every learner endpoint that returns attempts or progress', function () {
    $learner = User::factory()->create();
    leakAttempt($learner);
    $this->actingAs($learner, 'web');

    $paths = ['/api/v1/me', '/api/v1/progress/summary', '/api/v1/progress/activity', '/api/v1/progress/courses', '/api/v1/progress/assessments', '/api/v1/progress/skills', '/api/v1/progress/next', '/api/v1/progress/recent', '/api/v1/knowledge-map', '/api/v1/notifications', '/api/v1/search?q=phishing', '/api/v1/labs'];
    foreach ($paths as $path) {
        $this->getJson($path)->assertOk();
        expect($this->getJson($path)->getContent())->not->toContain(LEAK_MARK, '"debrief"');
    }
});

it('keeps them out of the admin user detail, the user list and the audit log', function () {
    $learner = User::factory()->create();
    leakAttempt($learner);
    $this->actingAs(User::factory()->admin()->create(), 'web');

    foreach (["/api/v1/admin/users/{$learner->id}", '/api/v1/admin/users', '/api/v1/admin/audit-logs'] as $path) {
        $this->getJson($path)->assertOk();
        expect($this->getJson($path)->getContent())->not->toContain(LEAK_MARK, '"debrief"');
    }
});
