package config_test

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/olgmaks/secretsantabot/internal/config"
	"github.com/olgmaks/secretsantabot/internal/services"
)

// Example beans: a Garage needs an Engine, an Engine needs Fuel.

type Fuel struct{ Octane int }

type Engine struct{ Fuel *Fuel }

type Garage struct{ Engine *Engine }

func NewFuel() *Fuel                   { return &Fuel{Octane: 95} }
func NewEngine(fuel *Fuel) *Engine     { return &Engine{Fuel: fuel} }
func NewGarage(engine *Engine) *Garage { return &Garage{Engine: engine} }

// A Vehicle is implemented by a Car, which needs an Engine; a Parking needs any Vehicle.

type Vehicle interface{ Drive() string }

type Car struct{ Engine *Engine }

func NewCar(engine *Engine) *Car { return &Car{Engine: engine} }

func (c *Car) Drive() string { return "driving on octane " + strconv.Itoa(c.Engine.Fuel.Octane) }

type Parking struct{ Vehicle Vehicle }

func NewParking(v Vehicle) *Parking { return &Parking{Vehicle: v} }

// ---------- ToConstructor ----------

func TestConstructorDependenciesAreCreatedAndInjected(t *testing.T) {
	c := config.NewIocContainer()
	// Binding order does not matter: nothing is created until it is asked for
	if err := c.Bind[*Garage]().ToConstructor(NewGarage); err != nil {
		t.Fatal(err)
	}
	if err := c.Bind[*Engine]().ToConstructor(NewEngine); err != nil {
		t.Fatal(err)
	}
	if err := c.Bind[*Fuel]().ToConstructor(NewFuel); err != nil {
		t.Fatal(err)
	}

	garage, err := c.GetInstance[*Garage]()
	if err != nil {
		t.Fatal(err)
	}

	if garage.Engine == nil || garage.Engine.Fuel == nil || garage.Engine.Fuel.Octane != 95 {
		t.Fatalf("dependencies not injected: %+v", garage)
	}
}

func TestInterfaceBoundToConstructor(t *testing.T) {
	c := config.NewIocContainer()
	c.Bind[*Fuel]().ToConstructor(NewFuel)
	c.Bind[*Engine]().ToConstructor(NewEngine)
	c.Bind[Vehicle]().ToConstructor(NewCar)      // NewCar(*Engine) *Car
	c.Bind[*Parking]().ToConstructor(NewParking) // NewParking(Vehicle) *Parking

	parking, err := c.GetInstance[*Parking]()
	if err != nil {
		t.Fatal(err)
	}

	if got := parking.Vehicle.Drive(); got != "driving on octane 95" {
		t.Errorf("Drive() = %q", got)
	}
	vehicle, _ := c.GetInstance[Vehicle]()
	if vehicle != parking.Vehicle {
		t.Error("the interface's bean is a singleton")
	}
	if _, ok := vehicle.(*Car); !ok {
		t.Errorf("Vehicle is %T, want *Car", vehicle)
	}
}

func TestConstructorErrorsAreReturned(t *testing.T) {
	c := config.NewIocContainer()
	noFuel := errors.New("no fuel")
	c.Bind[*Garage]().ToConstructor(NewGarage)
	c.Bind[*Engine]().ToConstructor(NewEngine)
	c.Bind[*Fuel]().ToConstructor(func() (*Fuel, error) { return nil, noFuel })

	_, err := c.GetInstance[*Garage]()

	if !errors.Is(err, noFuel) {
		t.Fatalf("err = %v, want it to wrap %v", err, noFuel)
	}
	// The message shows the path to the failing bean
	for _, part := range []string{"*config_test.Garage", "*config_test.Engine", "*config_test.Fuel"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not mention %s", err, part)
		}
	}
}

func TestConstructorMustReturnTheBoundType(t *testing.T) {
	c := config.NewIocContainer()

	err := c.Bind[Vehicle]().ToConstructor(NewFuel) // *Fuel has no Drive method
	if err == nil || !strings.Contains(err.Error(), "*config_test.Fuel does not implement config_test.Vehicle") {
		t.Errorf("interface: err = %v", err)
	}
	err = c.Bind[*Engine]().ToConstructor(NewFuel)
	if err == nil || !strings.Contains(err.Error(), "constructor returns *config_test.Fuel, want *config_test.Engine") {
		t.Errorf("concrete type: err = %v", err)
	}
	if _, err := c.GetInstance[Vehicle](); err == nil {
		t.Error("a rejected constructor must not be registered")
	}
}

func TestOnlyConstructorsCanBeBound(t *testing.T) {
	c := config.NewIocContainer()
	for name, notAConstructor := range map[string]any{
		"nil":              nil,
		"a value":          &Fuel{},
		"no result":        func() {},
		"only an error":    func() error { return nil },
		"second not error": func() (*Fuel, int) { return nil, 0 },
		"variadic":         func(...int) *Fuel { return nil },
		"too many results": func() (*Fuel, *Engine, error) { return nil, nil, nil },
	} {
		if err := c.Bind[*Fuel]().ToConstructor(notAConstructor); err == nil {
			t.Errorf("%s: registered, want an error", name)
		}
	}
}

// ---------- ToProvider ----------

func TestProviderBuildsBeanFromEnvironment(t *testing.T) {
	t.Setenv("FUEL_OCTANE", "98")
	c := config.NewIocContainer()
	c.Bind[*Fuel]().ToProvider(func() *Fuel {
		octane, _ := strconv.Atoi(os.Getenv("FUEL_OCTANE"))
		return &Fuel{Octane: octane}
	})
	c.Bind[*Engine]().ToConstructor(NewEngine) // gets the provider's *Fuel

	engine, err := c.GetInstance[*Engine]()
	if err != nil {
		t.Fatal(err)
	}

	if engine.Fuel.Octane != 98 {
		t.Errorf("Octane = %d, want 98 from FUEL_OCTANE", engine.Fuel.Octane)
	}
}

func TestInterfaceBoundToProvider(t *testing.T) {
	c := config.NewIocContainer()
	c.Bind[Vehicle]().ToProvider(func() Vehicle {
		return &Car{Engine: &Engine{Fuel: &Fuel{Octane: 100}}}
	})

	vehicle, err := c.GetInstance[Vehicle]()
	if err != nil {
		t.Fatal(err)
	}

	if got := vehicle.Drive(); got != "driving on octane 100" {
		t.Errorf("Drive() = %q", got)
	}
}

// ---------- ToInstance ----------

func TestInstanceIsUsedAsIs(t *testing.T) {
	c := config.NewIocContainer()
	fuel := &Fuel{Octane: 92}
	c.Bind[*Fuel]().ToInstance(fuel)
	c.Bind[*Engine]().ToConstructor(NewEngine)

	engine, err := c.GetInstance[*Engine]()
	if err != nil {
		t.Fatal(err)
	}

	if engine.Fuel != fuel {
		t.Error("the engine must get exactly the registered instance")
	}
}

func TestInterfaceBoundToInstance(t *testing.T) {
	c := config.NewIocContainer()
	car := &Car{Engine: NewEngine(NewFuel())}
	c.Bind[Vehicle]().ToInstance(car)

	vehicle, err := c.GetInstance[Vehicle]()
	if err != nil {
		t.Fatal(err)
	}

	if vehicle != car {
		t.Errorf("Vehicle = %v, want the registered car", vehicle)
	}
}

// ---------- every kind of bean ----------

func TestBeansAreSingletons(t *testing.T) {
	c := config.NewIocContainer()
	created := 0
	c.Bind[*Engine]().ToConstructor(NewEngine)
	c.Bind[*Fuel]().ToProvider(func() *Fuel {
		created++
		return NewFuel()
	})

	first, _ := c.GetInstance[*Fuel]()
	second, _ := c.GetInstance[*Fuel]()
	engine, err := c.GetInstance[*Engine]()
	if err != nil {
		t.Fatal(err)
	}

	if first != second || engine.Fuel != first {
		t.Error("every GetInstance and every injected dependency must be the same instance")
	}
	if created != 1 {
		t.Errorf("provider called %d times, want 1", created)
	}
}

func TestBeansAreCreatedOnFirstUse(t *testing.T) {
	c := config.NewIocContainer()
	constructorCalled := false
	c.Bind[*Fuel]().ToConstructor(func() *Fuel {
		constructorCalled = true
		return NewFuel()
	})
	if constructorCalled {
		t.Fatal("registering must not create the bean")
	}

	if _, err := c.GetInstance[*Fuel](); err != nil {
		t.Fatal(err)
	}

	if !constructorCalled {
		t.Fatal("GetInstance must create the bean")
	}
}

func TestBindingAgainReplacesTheBean(t *testing.T) {
	c := config.NewIocContainer()
	c.Bind[*Fuel]().ToConstructor(NewFuel)        // Octane 95
	c.Bind[*Fuel]().ToInstance(&Fuel{Octane: 98}) // replaces it, e.g. a test double

	fuel, err := c.GetInstance[*Fuel]()
	if err != nil {
		t.Fatal(err)
	}
	if fuel.Octane != 98 {
		t.Errorf("Octane = %d, want the replacement's 98", fuel.Octane)
	}

	c.Bind[*Fuel]().ToProvider(func() *Fuel { return &Fuel{Octane: 100} }) // and again
	fuel, _ = c.GetInstance[*Fuel]()
	if fuel.Octane != 100 {
		t.Errorf("Octane = %d, want the provider's 100", fuel.Octane)
	}
}

func TestMissingBean(t *testing.T) {
	c := config.NewIocContainer()
	c.Bind[*Engine]().ToConstructor(NewEngine) // needs *Fuel, which is not registered

	_, err := c.GetInstance[*Engine]()

	if err == nil || !strings.Contains(err.Error(), "no bean of type *config_test.Fuel") {
		t.Fatalf("err = %v", err)
	}
}

type Chicken struct{ Egg *Egg }

type Egg struct{ Chicken *Chicken }

func TestDependencyCycleIsAnError(t *testing.T) {
	c := config.NewIocContainer()
	c.Bind[*Chicken]().ToConstructor(func(e *Egg) *Chicken { return &Chicken{Egg: e} })
	c.Bind[*Egg]().ToConstructor(func(ch *Chicken) *Egg { return &Egg{Chicken: ch} })

	_, err := c.GetInstance[*Chicken]()

	want := "dependency cycle *config_test.Chicken -> *config_test.Egg -> *config_test.Chicken"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want %q", err, want)
	}
}

func TestConcurrentGetInstanceCreatesOneInstance(t *testing.T) {
	c := config.NewIocContainer()
	var mu sync.Mutex
	created := 0
	c.Bind[*Fuel]().ToProvider(func() *Fuel {
		mu.Lock()
		created++
		mu.Unlock()
		return NewFuel()
	})

	var wg sync.WaitGroup
	instances := make([]*Fuel, 20)
	for i := range instances {
		wg.Go(func() { instances[i], _ = c.GetInstance[*Fuel]() })
	}
	wg.Wait()

	if created != 1 {
		t.Errorf("created %d instances, want 1", created)
	}
	for _, f := range instances {
		if f != instances[0] {
			t.Fatal("goroutines got different instances")
		}
	}
}

// ---------- the app's own services ----------

// mainAppConfigured stands in for TelegramService, which would ask Telegram.
type mainAppConfigured struct{}

func (mainAppConfigured) HasMainApp() bool { return true }

func TestWiringRealServices(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_API_TOKEN", "123:abc")
	t.Setenv("PUBLIC_URL", "https://santa.example.com")
	t.Setenv("TELEGRAM_BOT_API_USERNAME", "SantaBot")
	cfg, err := config.FromEnv(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	c := config.NewIocContainer()
	c.Bind[config.Config]().ToInstance(cfg)
	c.Bind[services.MainAppChecker]().ToInstance(mainAppConfigured{})
	c.Bind[*services.LinkService]().ToConstructor(services.NewLinkService)               // (Config, MainAppChecker)
	c.Bind[*services.TextMessageService]().ToConstructor(services.NewTextMessageService) // (*LinkService)

	texts, err := c.GetInstance[*services.TextMessageService]()
	if err != nil {
		t.Fatal(err)
	}

	if got := texts.Participants(3); got != "3 учасники" {
		t.Errorf("Participants(3) = %q", got)
	}
	links, _ := c.GetInstance[*services.LinkService]()
	if got := links.Invite("ABC"); got != "https://t.me/SantaBot?startapp=ABC" {
		t.Errorf("Invite = %q, want the bot name from the environment", got)
	}
}
