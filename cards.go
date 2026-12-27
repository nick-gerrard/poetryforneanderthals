package main

import "slices"

// Card holds a clue pair: Easy is the 1-point word and Hard is the 3-point
// everyday phrase that builds on it.
//
// To add a card, append a Card{Easy: "...", Hard: "..."} entry to the matching
// themed slice in cards_<theme>.go (Title Case, US English, Easy is 1 word,
// Hard is 1-3 words, at most 24 characters, and contains Easy). Run `go test`
// to verify uniqueness, limits, and formatting.
type Card struct {
	Easy, Hard string
}

var deck = slices.Concat(
	cardsFood,
	cardsAnimals,
	cardsPlaces,
	cardsHome,
	cardsBody,
	cardsSports,
	cardsJobs,
	cardsTravel,
	cardsWeather,
	cardsHolidays,
	cardsMyths,
	cardsSchool,
	cardsTech,
	cardsIdioms,
)
