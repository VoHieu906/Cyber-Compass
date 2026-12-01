import type { components } from "@/lib/api/schema";

/** The roadmap API, from the generated contract (docs/API_SPECIFICATION.md#roadmap). Status is computed by the API. */
type Schemas = components["schemas"];

export type ReasonKey = Schemas["Reason"]["key"];
/** The contract leaves a reason's params open; the API only sends strings and numbers (§6.2). */
export type PathReason = { key: ReasonKey; params: Record<string, string | number> };
export type PathLesson = Schemas["TopicLesson"];
export type PathNode = Omit<Schemas["Node"], "reason"> & { reason: PathReason };
export type LearningPath = Omit<Schemas["Path"], "nodes"> & { nodes: PathNode[] };
export type PathVersion = Schemas["PathVersion"];
export type KnowledgeMapDomain = Schemas["MapDomain"];
export type KnowledgeMapTopic = Schemas["MapTopic"];
export type KnowledgeMap = Schemas["Map"];
