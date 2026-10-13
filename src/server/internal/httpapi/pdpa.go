package httpapi

import (
	"net/http"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
)

// getMyData answers everything Vein holds about the signed-in person
// (AC-61), as pdpa.Export gathers it, for them to download.
func getMyData(c *call) (int, any, error) {
	d, err := pdpa.Export(c.ctx, c.tx, c.principal.PersonID, c.now)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, d, nil
}

// getPersonData answers everything Vein holds about a person (AC-61), for
// someone who holds people.manage at their home unit, and covers every role
// the person is assigned (AC-06), to hand them when they ask, and records
// who exported it in person.data_exported. It is also how a deactivated
// person, who cannot sign in, gets their data until they are erased.
func getPersonData(c *call) (int, any, error) {
	p, err := c.managedPerson()
	if err != nil {
		return 0, nil, err
	}
	if err := c.checkCoversAssigned(p.ID); err != nil {
		return 0, nil, err
	}
	d, err := pdpa.Export(c.ctx, c.tx, p.ID, c.now)
	if err != nil {
		return 0, nil, err
	}
	if err := c.record(audit.Event{Action: "person.data_exported", TargetType: "person", TargetID: p.ID, TargetLabel: p.Name,
		ScopeUnitID: p.HomeUnitID}); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, d, nil
}

// erasePerson erases a person's data (AC-61), as pdpa.Erase does, for
// someone who holds people.manage at their home unit and covers every role
// the person is assigned (AC-06), read from their assignments as they are
// inactive, and answers the person as the people list shows them. An
// active person is 409 person_active: they are deactivated first. Erasing
// a person erased before answers 200 the same, changes nothing and records
// nothing.
func erasePerson(c *call) (int, any, error) {
	p, err := c.managedPerson()
	if err != nil {
		return 0, nil, err
	}
	if err := c.checkCoversAssigned(p.ID); err != nil {
		return 0, nil, err
	}
	if _, err := pdpa.Erase(c.ctx, c.tx, audit.Person(c.principal.PersonID), p.ID); err != nil {
		return 0, nil, err
	}
	if p, err = people.Get(c.ctx, c.tx, p.ID); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, personListOf(p), nil
}
