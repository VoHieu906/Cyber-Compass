package learning

// SectionUUIDs derives a lesson section's stable UUID from the lesson slug and the section key
// (the content module's rule, D20); exercise files name sections by key.
type SectionUUIDs func(lessonSlug, key string) string
