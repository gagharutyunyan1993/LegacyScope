package model

import "testing"

func TestParsedUnitAt(t *testing.T) {
	alone := &ParsedUnit{}
	unit := &ParsedUnit{AsSubfields: &ParsedUnit{}, AsParameters: &ParsedUnit{}, AsConstants: &ParsedUnit{}}
	expected := map[Place]*ParsedUnit{
		PlaceCode:        unit,
		PlaceStructure:   unit.AsSubfields,
		PlaceQualified:   unit.AsSubfields,
		PlaceInterface:   unit.AsParameters,
		PlacePrototype:   unit.AsParameters,
		PlaceEnumeration: unit.AsConstants,
	}
	for place, want := range expected {
		if unit.At(place) != want {
			t.Errorf("another meaning at %s", place)
		}
		if alone.At(place) != alone {
			t.Errorf("a text that means the same everywhere has another meaning at %s", place)
		}
	}
}
