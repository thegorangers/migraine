package drivers

import (
	"fmt"
	"io"
	"sync"

	"github.com/thegorangers/migraine/internal/utils"
)

type Drivers struct {
	drivers      map[string]Driver
	driversMutex sync.RWMutex
}

type Driver interface {
	// Open returns a new driver instance configured with parameters
	// coming from the URL string. Migrate will call this function
	// only once per instance.
	Open(url string) (Driver, error)

	// Close closes the underlying database instance managed by the driver.
	// Migrate will call this function only once per instance.
	Close() error

	// Lock should acquire a database lock so that only one migration process
	// can run at a time. Migrate will call this function before Run is called.
	// If the implementation can't provide this functionality, return nil.
	// Return database.ErrLocked if database is already locked.
	Lock() error

	// Unlock should release the lock. Migrate will call this function after
	// all migrations have been run.
	Unlock() error

	// Run applies a migration to the database. migration is guaranteed to be not nil.
	Run(migration io.Reader) error

	// SetVersion saves version and dirty state.
	// Migrate will call this function before and after each call to Run.
	// version must be >= -1. -1 means NilVersion.
	SetVersion(version int, dirty bool) error

	// Version returns the currently active version and if the database is dirty.
	// When no migration has been applied, it must return version -1.
	// Dirty means, a previous migration failed and user interaction is required.
	Version() (version int, dirty bool, err error)
}

func NewDrivers() *Drivers {
	return &Drivers{
		drivers:      make(map[string]Driver),
		driversMutex: sync.RWMutex{},
	}
}

// Open returns a new driver instance.
func (d *Drivers) Open(url string) (Driver, error) {
	scheme, err := utils.SchemeFromURL(url)
	if err != nil {
		return nil, err
	}

	d.driversMutex.RLock()
	drv, ok := d.drivers[scheme]
	d.driversMutex.RUnlock()
	if !ok {
		return nil, fmt.Errorf("database driver: unknown driver %v (forgotten import?)", scheme)
	}

	return drv.Open(url)
}

// Register globally registers a driver.
func (d *Drivers) Register(name string, driver Driver) {
	d.driversMutex.Lock()
	defer d.driversMutex.Unlock()
	if driver == nil {
		panic("Register driver is nil")
	}
	if _, dup := d.drivers[name]; dup {
		panic("Register called twice for driver " + name)
	}
	d.drivers[name] = driver
}

// List lists the registered drivers
func (d *Drivers) List() []string {
	d.driversMutex.RLock()
	defer d.driversMutex.RUnlock()
	names := make([]string, 0, len(d.drivers))
	for n := range d.drivers {
		names = append(names, n)
	}
	return names
}
