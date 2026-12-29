package internal_test

import "testing"

// The spec says of ends_at_blank_row and right_of what the guide and the code
// do (the owner's ruling, 29 December 2026): only the listed columns make a
// row blank, and the cell beside a label is the first filled one.
func TestTheSpecAndTheGuideSayOneThingOfABlankRowAndOfTheCellBesideALabel(t *testing.T) {
	const declaration = "### 10. Excel: the declaration"
	spec := docSection(t, fileSourcesSpec, declaration)
	holds(t, fileSourcesSpec+", "+declaration, spec,
		"a row where every listed column is blank", "a note in another column does not keep the table going", "the first filled cell to the right of a label")
	says(t, fileSourcesSpec+", "+declaration, spec, "`true`: the first blank row ends the table", "the value in the cell beside a label")
	const guide = "docs/reference/workbooks.md"
	holds(t, guide, readDoc(t, guide),
		"a row is blank when every listed column is blank in it", "a note beside the table does not make a blank row a row of data", "the first filled cell to the right of the cell that reads like this text")
}
