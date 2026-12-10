package interaction

import "encoding/json"

func jsonColumn(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(data)
}
