package meta

import "gopkg.in/yaml.v3"

// UnmarshalYAML defaults Escape to true: a column omitting `escape` must be
// HTML-escaped, never raw.
func (c *RegionColumn) UnmarshalYAML(n *yaml.Node) error {
	type plain RegionColumn
	p := plain{Escape: true}
	if err := n.Decode(&p); err != nil {
		return err
	}
	*c = RegionColumn(p)
	return nil
}
