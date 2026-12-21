package wow

import (
	"embed"
	"encoding/json"
	"fmt"
)

// Static game facts embedded in the binary. They are not user data and are
// never written at run time.
//
//go:embed data/vendor_goods.json data/faire.json data/holidays.json
var dataFS embed.FS

// VendorGood is an everyday item that NPC vendors sell without a limit.
type VendorGood struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	VendorType string `json:"vendor_type"`
}

// FaireData is the static Darkmoon Faire data.
type FaireData struct {
	Decks   []FaireDeck   `json:"decks"`
	TurnIns []FaireTurnIn `json:"turnins"`
}

// FaireDeck is a Darkmoon deck and the eight cards that build it.
type FaireDeck struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Trinket string `json:"trinket"`
	Cards   []Ref  `json:"cards"`
}

// FaireTurnIn is an item handed in for Darkmoon Faire prize tickets.
type FaireTurnIn struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Qty     int64  `json:"qty"`
	Tickets int64  `json:"tickets"`
	Rep     string `json:"rep,omitempty"`
}

func loadVendorGoods() ([]VendorGood, error) {
	var goods []VendorGood
	if err := readData("data/vendor_goods.json", &goods); err != nil {
		return nil, err
	}
	return goods, nil
}

func loadFaire() (FaireData, error) {
	var f FaireData
	err := readData("data/faire.json", &f)
	return f, err
}

func readData(name string, out any) error {
	b, err := dataFS.ReadFile(name)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("embedded %s: %w", name, err)
	}
	return nil
}

// mustLoad panics on broken embedded data: a build-time bug caught by tests.
func mustLoad[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
