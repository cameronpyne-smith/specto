package lighthouse

type Keeper struct {
	Name  string
	Shift string
}

func (k Keeper) OnDuty(hour int) bool {
	if k.Shift == "night" {
		return hour >= 18 || hour < 6
	}
	return hour >= 6 && hour < 18
}

func (k Keeper) Greeting() string {
	return "Keeper " + k.Name + " reporting for the " + k.Shift + " shift"
}
