<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Attributes\Fillable;
use Illuminate\Database\Eloquent\Attributes\Hidden;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;

/**
 * A learner's working state in a lab (one per learner and lab; reset starts it over). `state` holds the
 * scenario's working data and `debrief` the reasoning behind the answers: neither serializes with the
 * model, so a stray `$attempt` in any response cannot leak them. LabPresenter sends what a learner may see.
 */
#[Hidden(['state', 'debrief'])]
#[Fillable(['user_id', 'lab_id', 'state', 'state_version', 'scenario_version', 'action_count', 'checkpoints_passed', 'completed_at', 'restarted_at', 'debrief'])]
class LabAttempt extends Model
{
    protected $attributes = ['state_version' => 1, 'scenario_version' => 1, 'action_count' => 0, 'completed_at' => null, 'restarted_at' => null, 'debrief' => null];

    /** @return BelongsTo<User, $this> */
    public function user(): BelongsTo
    {
        return $this->belongsTo(User::class);
    }

    /** @return BelongsTo<Lab, $this> */
    public function lab(): BelongsTo
    {
        return $this->belongsTo(Lab::class);
    }

    protected function casts(): array
    {
        return [
            'state' => 'array',
            'checkpoints_passed' => 'array',
            'state_version' => 'integer',
            'action_count' => 'integer',
            'scenario_version' => 'integer',
            'completed_at' => 'datetime',
            'restarted_at' => 'datetime',
            'debrief' => 'array',
        ];
    }
}
