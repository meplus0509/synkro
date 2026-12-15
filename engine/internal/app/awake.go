package app

import "sync"

// Empêcher la mise en veille pendant les passages : un compteur, la demande est
// faite au système dès qu'un passage commence et retirée quand le dernier finit.
var (
	awakeMu sync.Mutex
	awakeN  int
	// awakeSet : demande (true) ou retire (false) le maintien en éveil ; nil hors Windows
	awakeSet func(on bool)
)

// stayAwake empêche la mise en veille jusqu'à l'appel de la fonction renvoyée.
func stayAwake() (release func()) {
	awakeMu.Lock()
	awakeN++
	if awakeN == 1 && awakeSet != nil {
		awakeSet(true)
	}
	awakeMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			awakeMu.Lock()
			awakeN--
			if awakeN == 0 && awakeSet != nil {
				awakeSet(false)
			}
			awakeMu.Unlock()
		})
	}
}
