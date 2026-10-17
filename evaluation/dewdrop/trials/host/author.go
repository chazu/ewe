package main

import (
	"bytes"
	"fmt"
	"github.com/chazu/tartan/internal/dewdrop/anatomy"
	"github.com/chazu/tartan/internal/dewdrop/component/catalog"
	"github.com/chazu/tartan/internal/dewdrop/netbuild"
	"github.com/chazu/tartan/internal/dewdrop/simulation"
	"gopkg.in/yaml.v3"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func author(base, addon string) (M, error) {
	data, err := os.ReadFile(filepath.Join(addon, "instance.yaml"))
	if err != nil {
		return nil, err
	}
	var instance struct {
		LatentAnatomy *catalog.LatentAnatomySpec `yaml:"latent_anatomy"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&instance); err != nil {
		return nil, err
	}
	if instance.LatentAnatomy == nil || !instance.LatentAnatomy.Enabled {
		return nil, fmt.Errorf("explicit instance latent_anatomy required")
	}
	cat := catalog.NewCatalog()
	if err := cat.LoadFromDirectory(base); err != nil {
		return nil, err
	}
	if err := cat.LoadFromDirectory(addon); err != nil {
		return nil, err
	}
	if err := cat.Validate(); err != nil {
		return nil, err
	}
	models := []M{}
	schemas := []M{}
	profiles := []M{}
	for _, id := range []string{"trial_coolant_eco", "trial_coolant_boost"} {
		m, ok := cat.GetModel(catalog.ModelID(id))
		if !ok {
			return nil, fmt.Errorf("missing model %s", id)
		}
		if err := m.Validate(cat); err != nil {
			return nil, err
		}
		// Load a fresh spec each time: preparation resolves and mutates the supplied spec.
		fresh := catalog.NewCatalog()
		if err := fresh.LoadFromDirectory(base); err != nil {
			return nil, err
		}
		spec, ok := fresh.GetSimulation("orbital_thermal_control")
		if !ok {
			return nil, fmt.Errorf("missing base sim")
		}
		for i := range spec.Components {
			c := &spec.Components[i]
			if c.ID == "loop_pump_a" {
				c.Model = catalog.ModelID(id)
				c.Type = ""
				c.Manufacturer = ""
				c.QualityTier = ""
				c.Rating = nil
				latent := *instance.LatentAnatomy
				c.LatentAnatomy = &latent
				c.FailureProfileID = ""
			}
		}
		sim, err := netbuild.NewBuilder(cat).BuildFromSpec(spec, 42, netbuild.BuildOptions{})
		if err != nil {
			return nil, err
		}
		c := sim.GetComponent("loop_pump_a")
		if c == nil || c.LatentAnatomy == nil {
			return nil, fmt.Errorf("model %s did not construct latent anatomy", id)
		}
		var pb *simulation.PumpBinding
		for _, b := range sim.Bindings() {
			if p, ok := b.(*simulation.PumpBinding); ok && p.ComponentID() == "loop_pump_a" {
				pb = p
			}
		}
		if pb == nil {
			return nil, fmt.Errorf("missing real pump binding for %s", id)
		}
		sc, ok := cat.GetLatentSchema(c.LatentAnatomy.LatentSchemaID)
		if !ok {
			return nil, fmt.Errorf("missing schema")
		}
		prof, ok := cat.GetFailureProfile(c.FailureState.FailureProfileID)
		if !ok {
			return nil, fmt.Errorf("missing profile")
		}
		mf, ok := cat.GetManufacturer(c.ManufacturerID)
		if !ok {
			return nil, fmt.Errorf("missing manufacturer")
		}
		outcomes := []M{}
		for _, mechanism := range []string{"pump_bearing_wear", "motor_burnout", "seal_degradation", "impeller_erosion", "controller_failure"} {
			clone := *c
			latent := *c.LatentAnatomy
			clone.LatentAnatomy = &latent
			parts, err := anatomy.NewResolver(anatomy.ResolverConfig{Seed: 42}).ResolveWithFailure(&clone, sc, prof, mf, mechanism, time.Second)
			if err != nil {
				return nil, err
			}
			roles := []M{}
			failed := ""
			for _, part := range parts.InternalComponents {
				role := anatomy.GetRoleForComponent(part)
				roles = append(roles, M{"id": role, "type": string(part.Type)})
				if string(part.ID) == parts.FailedComponentID {
					failed = role
				}
			}
			outcomes = append(outcomes, M{"mechanism": mechanism, "failed_role": failed, "parts": roles})
		}
		models = append(models, M{"id": id, "type": string(c.Type), "manufacturer": string(c.ManufacturerID), "quality_tier": strings.ToLower(string(c.ManufacturerInfluence.BaseQualityTier)), "head": float64(pb.NominalHead), "flow_rate": float64(pb.NominalFlowRate), "schema": string(sc.ID), "profile": string(prof.ID), "outcomes": outcomes})
	}
	for _, id := range []string{"trial_serviceable_pump"} {
		s, ok := cat.GetLatentSchema(catalog.LatentSchemaID(id))
		if !ok {
			return nil, fmt.Errorf("missing schema %s", id)
		}
		rs := []M{}
		for _, r := range s.Roles {
			rs = append(rs, M{"id": string(r.ID), "type": string(r.PartType), "quantity": r.Quantity, "required": r.Required})
		}
		schemas = append(schemas, M{"id": id, "roles": rs})
	}
	p, ok := cat.GetFailureProfile("trial_serviceable_failure")
	if !ok {
		return nil, fmt.Errorf("missing profile")
	}
	for _, m := range p.Mechanisms {
		roles := []string{}
		for _, r := range m.InternalCauses {
			roles = append(roles, string(r.RoleID))
		}
		sort.Strings(roles)
		profiles = append(profiles, M{"mechanism": string(m.MechanismID), "roles": roles, "weight": m.BaseWeight, "hazard_modifier": m.HazardModifier})
	}
	return M{"kind": "author", "models": models, "schemas": schemas, "profile": profiles}, nil
}
