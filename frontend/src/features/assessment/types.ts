import type { components } from "@/lib/api/schema";

/** The assessment API, from the generated contract (docs/API_SPECIFICATION.md#assessment). */
type Schemas = components["schemas"];

export type Band = Schemas["Band"];
export type DomainRef = Schemas["DomainRef"];
/** The scoring rules as the API states them (ARCHITECTURE §6.1). */
export type Formula = Schemas["Formula"];
export type ActiveAssessment = Schemas["ActiveAssessment"];
export type AttemptQuestion = Schemas["AttemptQuestion"];
export type Attempt = Schemas["Attempt"];
export type SavedAnswer = Schemas["SavedAnswer"];
export type ScoreRow = Schemas["ScoreRow"];
/** The correct option and explanation are present only for wrong or unanswered questions (D26). */
export type ReviewItem = Schemas["ReviewItem"];
export type NextStep = Schemas["NextStep"];
export type AttemptResult = Schemas["AssessmentResult"];
export type AttemptSummary = Schemas["AttemptSummary"];
