package exchangeclient

import (
	"bytes"
	"encoding/xml"
	"io"
	"strings"
)

type Node struct {
	Name     string
	Attr     map[string]string
	Text     string
	Children []*Node
	text     strings.Builder
}

func ParseXML(data []byte) (*Node, error) {
	return ParseXMLReader(bytes.NewReader(data))
}

func ParseXMLReader(reader io.Reader) (*Node, error) {
	decoder := xml.NewDecoder(reader)
	root := &Node{}
	stack := []*Node{root}
	for {
		token, e := decoder.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		switch t := token.(type) {
		case xml.StartElement:
			n := &Node{Name: t.Name.Local, Attr: map[string]string{}}
			for _, a := range t.Attr {
				n.Attr[a.Name.Local] = a.Value
			}
			parent := stack[len(stack)-1]
			parent.Children = append(parent.Children, n)
			stack = append(stack, n)
		case xml.CharData:
			stack[len(stack)-1].text.Write(t)
		case xml.EndElement:
			stack[len(stack)-1].Text = stack[len(stack)-1].text.String()
			stack = stack[:len(stack)-1]
		}
	}
	return root, nil
}
func (n *Node) All(name string) []*Node {
	out := []*Node{}
	if n.Name == name {
		out = append(out, n)
	}
	for _, c := range n.Children {
		out = append(out, c.All(name)...)
	}
	return out
}
func (n *Node) First(name string) *Node {
	if n.Name == name {
		return n
	}
	for _, c := range n.Children {
		if found := c.First(name); found.Name != "" {
			return found
		}
	}
	return &Node{Attr: map[string]string{}}
}

// OperationName parses the first operation element instead of slicing SOAP text.
func OperationName(operation string) string {
	decoder := xml.NewDecoder(strings.NewReader(operation))
	for {
		token, err := decoder.Token()
		if err != nil {
			return "unknown"
		}
		if start, ok := token.(xml.StartElement); ok {
			return start.Name.Local
		}
	}
}

func EscapeXML(value string) string {
	var out bytes.Buffer
	_ = xml.EscapeText(&out, []byte(value))
	return out.String()
}
