package kumaimport

import "strconv"

// ref is the ref in the document of the row with the id
func ref(id int64) string { return strconv.FormatInt(id, 10) }
