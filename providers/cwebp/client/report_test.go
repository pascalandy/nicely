package client

import "testing"

func TestBlockMaps(t *testing.T) {
	for mode, row := range map[string]string{
		"1": "..++", "2": ".-*X", "3": "00 09 26 127", "4": "0x00 0x01 0x03 0xff", "5": "0x00 0x01 0x02 0x03", "6": "  0   9  76 255",
	} {
		log := "Dimension: 63 x 17 (with alpha)\n" + row + " \n" + row + " \n"
		result, err := parse([]byte(log), "map", mode)
		if err != nil || result.Rows != 2 {
			t.Errorf("map %s: %+v %v", mode, result, err)
		}
	}
}
