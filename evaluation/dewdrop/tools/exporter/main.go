// Export catalog facts and real binding measurements without changing Tartan.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/chazu/tartan/internal/dewdrop/anatomy"
	"github.com/chazu/tartan/internal/dewdrop/component"
	"github.com/chazu/tartan/internal/dewdrop/component/catalog"
	"github.com/chazu/tartan/internal/dewdrop/network/electrical"
	"github.com/chazu/tartan/internal/dewdrop/simbuilder"
	"github.com/chazu/tartan/internal/dewdrop/simulation"
	"github.com/chazu/tartan/internal/dewdrop/units"
	"github.com/rs/zerolog"
	"gopkg.in/yaml.v3"
)

type M = map[string]any

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("usage: exporter TARTAN_CATALOG")
	}
	zerolog.SetGlobalLevel(zerolog.ErrorLevel)
	cat := catalog.NewCatalog()
	if err := cat.LoadFromDirectory(os.Args[1]); err != nil {
		return err
	}
	schemas := []M{}
	types := []M{}
	seenS := map[string]bool{}
	seenT := map[string]bool{}
	var visit func(string) error
	visit = func(id string) error {
		if seenS[id] {
			return nil
		}
		seenS[id] = true
		s, ok := cat.GetLatentSchema(catalog.LatentSchemaID(id))
		if !ok {
			return fmt.Errorf("missing schema %s", id)
		}
		roles := []M{}
		failures := []M{}
		// Preserve authored presence: the runtime int cannot distinguish an
		// omitted quantity from explicit zero, but the authoring audit must.
		data, err := os.ReadFile(filepath.Join(os.Args[1], "latent_schemas", id+".yaml"))
		if err != nil {
			return err
		}
		var raw struct {
			Roles []struct {
				ID       string `yaml:"id"`
				Quantity *int   `yaml:"quantity"`
			} `yaml:"roles"`
		}
		if err := yaml.Unmarshal(data, &raw); err != nil {
			return err
		}
		if len(raw.Roles) != len(s.Roles) {
			return fmt.Errorf("raw/resolved role count differs for %s", id)
		}
		for i, r := range s.Roles {
			if raw.Roles[i].ID != string(r.ID) {
				return fmt.Errorf("raw/resolved role order differs for %s", id)
			}
			q := 1
			if raw.Roles[i].Quantity != nil {
				q = *raw.Roles[i].Quantity
			}
			roles = append(roles, M{"id": r.ID, "type": r.PartType, "quantity": q})
			if !seenT[string(r.PartType)] {
				seenT[string(r.PartType)] = true
				t, ok := cat.GetComponentType(r.PartType)
				if !ok {
					return fmt.Errorf("missing type %s", r.PartType)
				}
				types = append(types, M{"id": r.PartType, "schema": t.LatentSchemaID})
				if t.LatentSchemaID != "" {
					if err := visit(string(t.LatentSchemaID)); err != nil {
						return err
					}
				}
			}
		}
		keys := []string{}
		for k := range s.FailureRoleCandidates {
			keys = append(keys, string(k))
		}
		sort.Strings(keys)
		for _, k := range keys {
			rs := []string{}
			for _, r := range anatomy.EffectiveFailureCandidates(nil, s, catalog.FailureMechanismID(k)) {
				rs = append(rs, string(r.RoleID))
			}
			failures = append(failures, M{"mechanism": k, "roles": rs})
		}
		schemas = append(schemas, M{"id": id, "roles": roles, "failures": failures})
		return nil
	}
	for _, id := range []string{"std_centrifugal_pump", "std_coolant_pump", "std_three_way_valve"} {
		if err := visit(id); err != nil {
			return err
		}
	}
	sort.Slice(schemas, func(i, j int) bool { return schemas[i]["id"].(string) < schemas[j]["id"].(string) })
	sort.Slice(types, func(i, j int) bool { return fmt.Sprint(types[i]["id"]) < fmt.Sprint(types[j]["id"]) })
	spec, ok := cat.GetSimulation("orbital_thermal_control")
	if !ok {
		return fmt.Errorf("missing orbital fixture")
	}
	if _, err := simbuilder.PrepareSimulation(spec, cat, simbuilder.PrepareOptions{}); err != nil {
		return err
	}
	deps := []M{}
	for _, c := range spec.Components {
		if c.OnBus != "" {
			deps = append(deps, M{"from": c.ID, "to": c.OnBus, "kind": "power"})
		}
		if c.ProvidesBus != "" {
			deps = append(deps, M{"from": c.ProvidesBus, "to": c.ID, "kind": "power"})
		}
		if c.Drives != "" {
			deps = append(deps, M{"from": c.Drives, "to": c.ID, "kind": "drive"})
		}
	}
	// Resolve actual forensic anatomy to observe nested runtime capability and culprit.
	parent := component.NewComponent("pump", "centrifugal_pump", "orbital_systems")
	parent.Wear = .3
	parent.ManufacturerInfluence.BaseQualityTier = catalog.QualityStandard
	parent.LatentAnatomy = &component.LatentAnatomy{LatentSchemaID: "std_centrifugal_pump", RandomSeed: 12345}
	schema, _ := cat.GetLatentSchema("std_centrifugal_pump")
	mfg, ok := cat.GetManufacturer("orbital_systems")
	if !ok {
		return fmt.Errorf("missing manufacturer")
	}
	resolved, err := anatomy.NewResolver(anatomy.ResolverConfig{Seed: 42}).ResolveWithFailure(parent, schema, nil, mfg, "shaft_seize", time.Second)
	if err != nil {
		return err
	}
	nested := false
	inspection := []M{}
	parts := []M{}
	for _, p := range resolved.InternalComponents {
		if p.LatentAnatomy != nil {
			// A single supported child cannot certify all reachable schemas.
			// Refuse a stale coarse projection if the runtime capability changes;
			// extend the snapshot to per-schema evidence before claiming support.
			return fmt.Errorf("nested anatomy now exists for %s: per-schema capability capture required", p.ID)
		}
		role := anatomy.GetRoleForComponent(p)
		parts = append(parts, M{"id": p.ID, "role": role, "type": p.Type, "wear": p.Wear, "quality": p.ManufacturerInfluence.QualityModifiers["quality"], "nested": p.LatentAnatomy != nil})
		if string(p.ID) == resolved.FailedComponentID {
			inspection = append(inspection, M{"subject": "pump", "role": role, "status": "failed"})
		}
	}
	// Actual profile precedence is exported separately as an additional real query.
	profiles := []M{}
	keys := []string{}
	for k := range cat.FailureProfiles {
		keys = append(keys, string(k))
	}
	sort.Strings(keys)
	for _, id := range keys {
		p := cat.FailureProfiles[catalog.FailureProfileID(id)]
		ct, ok := cat.GetComponentType(p.ComponentTypeID)
		if !ok || ct.LatentSchemaID != "std_centrifugal_pump" {
			continue
		}
		for _, m := range p.Mechanisms {
			if len(m.InternalCauses) > 0 {
				rs := []string{}
				for _, r := range anatomy.EffectiveFailureCandidates(p, schema, m.MechanismID) {
					rs = append(rs, string(r.RoleID))
				}
				profiles = append(profiles, M{"id": id + "/" + string(m.MechanismID), "subject": "pump", "schema": string(ct.LatentSchemaID), "mechanism": m.MechanismID, "override": true, "override_roles": rs})
			}
		}
	}
	traces, raw, err := measureConverter()
	if err != nil {
		return err
	}
	out := M{"types": types, "schemas": schemas, "dependencies": deps, "runtime_nested": nested, "inspection": inspection, "parts": parts, "profile_queries": profiles, "traces": traces, "raw_converter": raw, "seed": 42}
	return json.NewEncoder(os.Stdout).Encode(out)
}

// This is a real binding + electrical solver fixture. Only steady operating
// points become balance samples; raw transients remain available for audit.
func measureConverter() ([]M, []M, error) {
	dc := simulation.NewDCDCConverterBinding(simulation.DCDCConverterConfig{ComponentID: "dc", EdgeID: "out", RatedInputVoltage: 24, RatedOutputVoltage: 12, RatedPower: 5000, RatedCurrent: 417, Efficiency: .95, BrownoutVoltage: 12, InternalResistance: .01})
	ci := simulation.NewConverterInputLoadBinding(simulation.ConverterInputLoadConfig{ComponentID: "dc", EdgeID: "in", RatedInputVoltage: 24, Efficiency: .95})
	c := component.NewComponent("dc", "dc_dc_converter", "orbital_systems")
	c.TypedState = &component.PowerElectronicsState{}
	n := electrical.NewNetwork()
	for _, node := range []*electrical.Node{{ID: "g"}, {ID: "input", External: true, ExternalVoltage: 24}, {ID: "output"}} {
		if err := n.AddNode(node); err != nil {
			return nil, nil, err
		}
	}
	n.ReferenceNodeID = "g"
	in := &electrical.Edge{ID: "in", FromNodeID: "input", ToNodeID: "g", Resistance: 1e12}
	out := &electrical.Edge{ID: "out", FromNodeID: "g", ToNodeID: "output", Resistance: .01, Type: electrical.EdgeBattery}
	load := &electrical.Edge{ID: "load", FromNodeID: "output", ToNodeID: "g", Resistance: .6}
	for _, e := range []*electrical.Edge{in, out, load} {
		if err := n.AddEdge(e); err != nil {
			return nil, nil, err
		}
	}
	traces := []M{}
	raw := []M{}
	tick := 0
	for _, phase := range []struct {
		name             string
		vin              float64
		disabled, failed bool
		load             float64
	}{{"normal", 24, false, false, .6}, {"unpowered", 0, false, false, .6}, {"recovered", 24, false, false, .6}, {"disabled", 24, true, false, .6}, {"failed", 24, false, true, .6}, {"restored", 24, false, false, .6}, {"light_load", 24, false, false, 60}} {
		samples := []M{}
		n.Nodes["input"].ExternalVoltage = units.Voltage(phase.vin)
		load.Resistance = units.ElectricalResistance(phase.load)
		state := component.MustGetState[component.PowerElectronicsState](c)
		state.Disabled = phase.disabled
		c.Status = component.StatusOK
		if phase.failed {
			c.Status = component.StatusFailed
		}
		for i := 0; i < 12; i++ {
			tick++
			dc.ApplyToNetwork(c, out)
			ci.ApplyToNetwork(c, in)
			if err := n.Solve(); err != nil {
				return nil, nil, err
			}
			dc.ApplyToComponent(out, c)
			ci.ApplyToComponent(in, c)
			s := component.MustGetState[component.PowerElectronicsState](c)
			pin := s.InputVoltage * s.InputCurrent
			pout := s.OutputVoltage * s.OutputCurrent
			sample := M{"time": float64(tick) * .1, "input_w": pin, "output_w": pout, "loss_w": s.PowerDissipated, "stored_delta_w": 0}
			raw = append(raw, M{"phase": phase.name, "sample": sample, "input_voltage": s.InputVoltage, "output_voltage": s.OutputVoltage, "output_emf": out.EMF})
			if i >= 10 {
				samples = append(samples, sample)
			}
		}
		traces = append(traces, M{"id": "converter_" + phase.name, "kind": "real_go_binding_steady_state", "samples": samples, "tolerance_w": .001})
	}
	return traces, raw, nil
}
