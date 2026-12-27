package main

// Card holds a two-tier prompt: Easy (1 point) and Hard (3 points).
type Card struct {
	Easy, Hard string
}

// Placeholder deck; replaced by the full deck from branch cards.
var deck = []Card{
	{Easy: "Birthday", Hard: "Birthday Cake"},
	{Easy: "Tooth", Hard: "Tooth Fairy"},
	{Easy: "Fire", Hard: "Firefighter"},
	{Easy: "Snow", Hard: "Snowman"},
	{Easy: "Sun", Hard: "Sunflower"},
	{Easy: "Rain", Hard: "Rainbow"},
	{Easy: "Star", Hard: "Starfish"},
	{Easy: "Book", Hard: "Bookworm"},
	{Easy: "Tree", Hard: "Treehouse"},
	{Easy: "Moon", Hard: "Moonwalk"},
	{Easy: "Ice", Hard: "Ice Cream"},
	{Easy: "Camp", Hard: "Campfire"},
}
