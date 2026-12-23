package typescript_timing_project

import (
	"slices"
	"strings"
)

// moduleCount is how many modules the project has, which sets how long a run over it takes. A change to it is a change
// to the project, so its digest moves and no landing's time is compared across it. A cold run's memory grows with it
// too, and a run near the ceiling cohere sets itself, half the memory free, collects garbage, whose instructions vary
// with what else the Mac holds.
const moduleCount = 480

// plantedCount is how many modules hold a function that writes over its parameter, which no-param-reassign finds and
// offers no fix or suggestion for: the findings of a run over the project. With nothing to offer, the file's verdict
// stays in cohere's cache, so an edit elsewhere never judges it again. It divides moduleCount.
const plantedCount = 10

// The words a module is named from, each six letters. The first word goes round its list, and each round moves the
// second word one further along its own, so no two of the first 500 modules have one name.
var (
	materials = []string{"Copper", "Golden", "Silver", "Velvet", "Willow", "Marble", "Quartz", "Indigo", "Pewter",
		"Cobalt", "Walnut", "Bamboo", "Purple", "Cotton", "Enamel", "Bronze", "Ginger", "Violet", "Sienna", "Maroon"}
	objects = []string{"Anchor", "Barrel", "Basket", "Beacon", "Bridge", "Candle", "Cradle", "Kettle", "Ladder",
		"Locket", "Mirror", "Paddle", "Saddle", "Teapot", "Violin", "Jacket", "Pillow", "Ribbon", "Hammer", "Shovel",
		"Wallet", "Bucket", "Helmet", "Carpet", "Napkin"}
	areas = []string{"meadow", "harbor", "valley", "forest", "island", "canyon", "lagoon", "desert", "summit",
		"jungle", "stream", "tundra", "garden", "plains", "shores", "ravine"}
)

// The words a module's fields and statuses are chosen from.
var (
	numberNames = []string{"weight", "height", "width", "quantity", "capacity", "balance", "priority", "distance",
		"elevation", "temperature", "thickness", "brightness"}
	textNames = []string{"color", "origin", "material", "supplier", "region", "finish", "pattern", "maker"}
	flagNames = []string{"isFragile", "isSealed", "hasLabel", "isReserved", "hasCover", "isPolished"}
	statuses  = []string{"Waiting", "Packed", "Stored", "Shipped", "Repaired", "Inspected", "Returned", "Retired"}
)

// The values a module's index chooses its functions' numbers, texts and class names from.
var (
	weights        = []string{"0.5", "1.25", "2", "0.75", "3.5", "1.5", "0.25"}
	texts          = []string{"Unknown", "Plain", "Northern", "Woven", "Local"}
	textSizes      = []string{"sm", "base", "lg", "xl"}
	cardClassNames = []string{"rounded-sm border p-4", "rounded-lg border p-3 shadow-xs", "border-b py-3",
		"rounded-xl p-5 shadow-sm", "border-l-4 pl-4"}
)

// numberField is a number a module's record holds, as the templates write it.
type numberField struct {
	Name, Title, Weight       string
	Initial, Minimum, Maximum int
}

// textField is a text a module's record holds.
type textField struct{ Name, Initial string }

// flagField is a boolean a module's record holds, its Title the name with its question left out.
type flagField struct {
	Name, Title string
	Initial     bool
}

// transition is a status and the one after it, empty at the last.
type transition struct{ From, To string }

// module is one module of the project as the templates read it, every part of it chosen by its Index alone.
type module struct {
	Index int
	// Name is the module's name, CopperAnchor, Variable the same as a variable, copperAnchor, and Phrase as a person
	// reads it, copper anchor, with the article that goes before it.
	Name, Variable, Phrase, Article, ArticleTitle string
	// Area is the folder the module's files sit in, inside the folder of each file's kind.
	Area        string
	Numbers     []numberField
	Texts       []textField
	Flags       []flagField
	Statuses    []string
	Transitions []transition
	// Parents are the modules this one's record holds, each of a lower index, so the imports make layers and no circle.
	Parents []module
	// Places is how many places its numbers are rounded to, Gap and TextSize what its class names say.
	Places, Gap             int
	TextSize, CardClassName string
	// Planted is whether it holds the function a finding is made on (plantedCount).
	Planted bool
}

// Every reports whether the module is one of each `count` that a template writes a part for, the one at the remainder.
func (module module) Every(count int, remainder int) bool {
	return module.Index%count == remainder
}

// modules are the project's modules, in order of index.
func modules() []module {
	made := make([]module, 0, moduleCount)
	for index := range moduleCount {
		material := materials[index%len(materials)]
		object := objects[(index+index/len(materials))%len(objects)]
		each := module{
			Index:         index,
			Name:          material + object,
			Variable:      strings.ToLower(material) + object,
			Phrase:        strings.ToLower(material + " " + object),
			Article:       "a",
			ArticleTitle:  "A",
			Area:          areas[index%len(areas)],
			Places:        index % 3,
			Gap:           1 + index%4,
			TextSize:      textSizes[index/2%len(textSizes)],
			CardClassName: cardClassNames[index%len(cardClassNames)],
			Planted:       index%(moduleCount/plantedCount) == 0,
		}
		if strings.ContainsAny(material[:1], "AEIOU") {
			each.Article, each.ArticleTitle = "an", "An"
		}
		each.addFields()
		each.addStatuses()
		for _, parent := range []int{index / 2, index / 3} {
			if index >= 4 && (len(each.Parents) == 0 || each.Parents[0].Index != parent) {
				each.Parents = append(each.Parents, made[parent])
			}
		}
		made = append(made, each)
	}
	return made
}

// addFields chooses the fields of the module's record. Each stride shares no factor with its list's length, so a
// module never has one field twice.
func (module *module) addFields() {
	for position := range 2 + module.Index%3 {
		name := numberNames[(module.Index+position*5)%len(numberNames)]
		minimum := (module.Index + position) % 5
		module.Numbers = append(module.Numbers, numberField{
			Name:    name,
			Title:   titled(name),
			Weight:  weights[(module.Index+position)%len(weights)],
			Initial: minimum + 1 + position,
			Minimum: minimum,
			Maximum: 100 * (1 + (module.Index+position)%9),
		})
	}
	for position := range 1 + module.Index/2%3 {
		module.Texts = append(module.Texts, textField{
			Name:    textNames[(module.Index+position*3)%len(textNames)],
			Initial: texts[(module.Index+position)%len(texts)],
		})
	}
	for position := range 1 + module.Index%2 {
		name := flagNames[(module.Index+position*5)%len(flagNames)]
		module.Flags = append(module.Flags, flagField{
			Name:    name,
			Title:   strings.TrimPrefix(strings.TrimPrefix(name, "is"), "has"),
			Initial: (module.Index+position)%3 == 0,
		})
	}
}

// addStatuses chooses the statuses of the module's record and how one follows another.
func (module *module) addStatuses() {
	for position := range 3 + module.Index/3%2 {
		module.Statuses = append(module.Statuses, statuses[(module.Index+position)%len(statuses)])
	}
	for position, status := range module.Statuses {
		next := transition{From: status}
		if position+1 < len(module.Statuses) {
			next.To = module.Statuses[position+1]
		}
		module.Transitions = append(module.Transitions, next)
	}
}

// fieldNames are the name of every field any module can have, sorted, for the labels the components show.
func fieldNames() []string {
	names := slices.Concat(numberNames, textNames, flagNames)
	slices.Sort(names)
	return names
}

// titled is the name with its first letter a capital.
func titled(name string) string {
	return strings.ToUpper(name[:1]) + name[1:]
}
