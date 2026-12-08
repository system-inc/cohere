// The fixture is a module of its own, so TestTheGateFindsEveryPlantedConversion loads it from testdata's copy outside
// the repository, under `GOWORK=off`, rather than as a package of cohere's module.
module example.com/value_gate

go 1.27
