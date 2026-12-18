package config

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
)

// IocContainer creates and holds singletons. Each bean is bound to a type with
// Bind[T]() and one of its To... methods, and created once, on the first
// GetInstance; a constructor gets the other beans it needs, matched by its parameter types.
//
//	c := config.NewIocContainer()
//	c.Bind[config.Config]().ToInstance(cfg)
//	c.Bind[*Fuel]().ToProvider(func() *Fuel { return &Fuel{Octane: 95} })
//	c.Bind[*Engine]().ToConstructor(NewEngine) // NewEngine(*Fuel) *Engine
//	c.Bind[Vehicle]().ToConstructor(NewCar)    // interface -> implementation
//
//	engine, err := c.GetInstance[*Engine]()
type IocContainer struct {
	mu           sync.Mutex
	constructors map[reflect.Type]reflect.Value // bean type -> constructor
	singletons   map[reflect.Type]reflect.Value // bean type -> created instance
	resolving    []reflect.Type                 // beans being created, to detect cycles
}

func NewIocContainer() *IocContainer {
	return &IocContainer{
		constructors: map[reflect.Type]reflect.Value{},
		singletons:   map[reflect.Type]reflect.Value{},
	}
}

// binds a bean of type T, an interface
// or a concrete type; To... then
// says how its instance is made
//
// Binding a type again replaces the earlier binding.
func (c *IocContainer) Bind[T any]() *Binding[T] {
	return &Binding[T]{container: c}
}

// Binding is a bean type waiting for its implementation, see Bind.
type Binding[T any] struct {
	container *IocContainer
}

// ToConstructor makes the bean with constructor, a function
// func(dependencies...) R or func(dependencies...) (R, error), where R is T or, when T is an
// interface, a type implementing it. Its parameters are filled with other beans of those types.
func (r *Binding[T]) ToConstructor(constructor any) error {
	bean := reflect.TypeFor[T]()
	v := reflect.ValueOf(constructor)
	if !v.IsValid() || v.Kind() != reflect.Func {
		return fmt.Errorf("ioc: %T is not a constructor function", constructor)
	}
	ct := v.Type()
	returnsOne := ct.NumOut() == 1 || ct.NumOut() == 2 && ct.Out(1) == errorType
	if ct.IsVariadic() || !returnsOne || ct.Out(0) == errorType {
		return fmt.Errorf("ioc: %s is not a constructor, want func(dependencies...) %s or (%s, error)",
			ct, bean, bean)
	}
	if result := ct.Out(0); !result.AssignableTo(bean) {
		if bean.Kind() == reflect.Interface {
			return fmt.Errorf("ioc: %s does not implement %s", result, bean)
		}
		return fmt.Errorf("ioc: constructor returns %s, want %s", result, bean)
	}
	r.container.register(bean, asBeanType(v, bean))
	return nil
}

// ToProvider makes the bean with provider, which builds it on its own: use it for
// beans made from values the container cannot inject, such as strings from the environment.
// The provider must not call GetInstance (the container is locked while it runs); a bean that
// needs other beans uses ToConstructor.
func (r *Binding[T]) ToProvider(provider func() T) {
	if provider == nil {
		panic(fmt.Sprintf("ioc: Bind[%s]().ToProvider(nil)", reflect.TypeFor[T]()))
	}
	r.container.register(reflect.TypeFor[T](), reflect.ValueOf(provider))
}

// ToInstance uses instance, a ready value, as the bean.
func (r *Binding[T]) ToInstance(instance T) {
	c := r.container
	bean := reflect.TypeFor[T]()
	v := reflect.New(bean).Elem()
	v.Set(reflect.ValueOf(&instance).Elem())
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.constructors, bean)
	c.singletons[bean] = v
}

// retrieves the instance from app context
// bean retrieve from the container
//
// The first call for a type creates the bean (and, first, the beans it depends on);
// later calls return the same instance.
func (c *IocContainer) GetInstance[T any]() (T, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var bean T
	v, err := c.instance(reflect.TypeFor[T]())
	if err != nil {
		return bean, err
	}
	reflect.ValueOf(&bean).Elem().Set(v)
	return bean, nil
}

var errorType = reflect.TypeFor[error]()

// register stores the constructor of a bean type, replacing an earlier binding.
func (c *IocContainer) register(bean reflect.Type, constructor reflect.Value) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.constructors[bean] = constructor
	delete(c.singletons, bean)
}

// asBeanType wraps a constructor whose result is assignable to bean (an implementation of an
// interface) into one that returns bean itself, so the instance is stored under the bean type.
func asBeanType(constructor reflect.Value, bean reflect.Type) reflect.Value {
	ct := constructor.Type()
	if ct.Out(0) == bean {
		return constructor
	}
	ins := make([]reflect.Type, ct.NumIn())
	for i := range ins {
		ins[i] = ct.In(i)
	}
	outs := []reflect.Type{bean}
	if ct.NumOut() == 2 {
		outs = append(outs, errorType)
	}
	return reflect.MakeFunc(reflect.FuncOf(ins, outs, false), func(args []reflect.Value) []reflect.Value {
		out := constructor.Call(args)
		instance := reflect.New(bean).Elem()
		if len(out) == 2 && !out[1].IsNil() {
			return []reflect.Value{instance, out[1]}
		}
		instance.Set(out[0])
		return append([]reflect.Value{instance}, out[1:]...)
	})
}

// instance returns the singleton of type t, creating it if needed; c.mu is held.
func (c *IocContainer) instance(t reflect.Type) (reflect.Value, error) {
	if v, ok := c.singletons[t]; ok {
		return v, nil
	}
	constructor, ok := c.constructors[t]
	if !ok {
		return reflect.Value{}, fmt.Errorf("ioc: no bean of type %s is registered", t)
	}
	if slices.Contains(c.resolving, t) {
		return reflect.Value{},
			fmt.Errorf("ioc: dependency cycle %s", path(append(c.resolving, t)))
	}
	c.resolving = append(c.resolving, t)
	defer func() { c.resolving = c.resolving[:len(c.resolving)-1] }()

	// Create the dependencies, then the bean
	ct := constructor.Type()
	args := make([]reflect.Value, ct.NumIn())
	for i := range args {
		dependency, err := c.instance(ct.In(i))
		if err != nil {
			return reflect.Value{}, fmt.Errorf("creating %s: %w", t, err)
		}
		args[i] = dependency
	}
	out := constructor.Call(args)
	if len(out) == 2 && !out[1].IsNil() {
		return reflect.Value{}, fmt.Errorf("ioc: creating %s: %w", t, out[1].Interface().(error))
	}
	c.singletons[t] = out[0]
	return out[0], nil
}

// path formats a chain of bean types as "A -> B -> A".
func path(types []reflect.Type) string {
	names := make([]string, len(types))
	for i, t := range types {
		names[i] = t.String()
	}
	return strings.Join(names, " -> ")
}
