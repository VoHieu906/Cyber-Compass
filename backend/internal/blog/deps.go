package blog

import "context"

// Sections is what the reader needs from the content module: a post's sections as readers get
// them (images resolved, 3D code withheld when scripts are off).
type Sections interface {
	PostSections(ctx context.Context, postID uint64) ([]map[string]any, error)
}

// Disk turns a stored path into the public URL of the file.
type Disk interface {
	URL(name string) string
}
