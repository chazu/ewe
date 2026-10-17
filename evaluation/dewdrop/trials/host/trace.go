package main

import (
	"fmt"
	"github.com/chazu/tartan/internal/dewdrop/component"
	"github.com/chazu/tartan/internal/dewdrop/network/electrical"
	"github.com/chazu/tartan/internal/dewdrop/network/fluid"
	nt "github.com/chazu/tartan/internal/dewdrop/network/thermal"
	"github.com/chazu/tartan/internal/dewdrop/simulation"
	"github.com/chazu/tartan/internal/dewdrop/simulation/mechanical"
	ht "github.com/chazu/tartan/internal/dewdrop/simulation/thermal"
	"github.com/chazu/tartan/internal/dewdrop/units"
	"math"
	"time"
)

func traces(id string, head float64) (M, error) {
	runs := []M{}
	for _, dt := range []float64{.01, .005} {
		r, e := trace(id, head, dt)
		if e != nil {
			return nil, e
		}
		runs = append(runs, r)
	}
	return M{"id": id, "kind": "trace", "runs": runs, "_execution": M{"pump_hits": simulation.TrialMutationHits, "thermal_hits": ht.TrialMutationHits, "integrator_hits": nt.TrialMutationHits}}, nil
}
func trace(id string, head, dt float64) (M, error) {
	motor := component.NewComponent("motor", "electric_motor_integrated", "orbital_systems")
	motor.ContinuousState.Temperature = 20
	motor.TypedState = &component.MotorState{SpeedSetpoint: 1}
	pump := component.NewComponent("pump", "coolant_pump", "orbital_systems")
	pump.TypedState = &component.PumpState{}
	hxcomp := component.NewComponent("hx", "heat_exchanger", "orbital_systems")
	yes := true
	mb := simulation.NewMotorElectricalBinding(simulation.MotorElectricalConfig{ComponentID: "motor", EdgeID: "motor", RatedVoltage: 28, RatedCurrent: 10, RatedPower: 100, WindingResistance: 1, BackEMFConstant: .08, RotorInertia: .01, FrictionCoefficient: .001, LoadTorqueCoefficient: .00001, ControllerEnabled: &yes, CurrentLimit: 20, DutyCycleRampRate: 1, MaxBusVoltage: 28})
	en := electrical.NewNetwork()
	for _, n := range []*electrical.Node{{ID: "ground"}, {ID: "bus", External: true, ExternalVoltage: 28}} {
		if err := en.AddNode(n); err != nil {
			return nil, err
		}
	}
	en.ReferenceNodeID = "ground"
	me := &electrical.Edge{ID: "motor", FromNodeID: "bus", ToNodeID: "ground", Resistance: 1}
	if err := en.AddEdge(me); err != nil {
		return nil, err
	}
	fn := fluid.NewNetwork()
	fn.ReferenceNodeID = "tank"
	for _, n := range []*fluid.Node{{ID: "tank", External: true, ExternalPressure: 100000}, {ID: "out"}} {
		if err := fn.AddNode(n); err != nil {
			return nil, err
		}
	}
	pe := &fluid.Edge{ID: "pump", FromNodeID: "tank", ToNodeID: "out", Type: fluid.EdgePump, Resistance: 1}
	pipe := &fluid.Edge{ID: "pipe", FromNodeID: "out", ToNodeID: "tank", Type: fluid.EdgePipe, Resistance: 200000000}
	for _, e := range []*fluid.Edge{pe, pipe} {
		if err := fn.AddEdge(e); err != nil {
			return nil, err
		}
	}
	pb := simulation.NewPumpBinding(simulation.PumpBindingConfig{ComponentID: "pump", EdgeID: "pump", NominalHead: units.PumpHead(head), NominalFlowRate: .0003, NominalShaftSpeed: 300, MaxFlowRatio: 3})
	sim := simulation.New(fn, simulation.Config{Seed: 42})
	for _, c := range []*component.Component{motor, pump, hxcomp} {
		if err := sim.AddComponent(c); err != nil {
			return nil, err
		}
	}
	if err := sim.AddMechanicalCoupling(mechanical.NewMechanicalCoupling(mechanical.MechanicalCouplingConfig{MotorComponentID: "motor", LoadComponentID: "pump", Efficiency: 1, GearRatio: 1})); err != nil {
		return nil, err
	}
	tn := nt.NewNetwork()
	hot := &nt.Node{ID: "hot", Temperature: 80, ThermalMass: 10000}
	cold := &nt.Node{ID: "cold", Temperature: 20, ThermalMass: 12000}
	ambient := &nt.Node{ID: "ambient", Temperature: 20, External: true, ExternalTemp: 20}
	for _, n := range []*nt.Node{hot, cold, ambient} {
		if err := tn.AddNode(n); err != nil {
			return nil, err
		}
	}
	tn.AmbientNodeID = "ambient"
	capacity := func() (float64, float64) { v := math.Abs(float64(pe.FlowRate)) * 1000 * 4200; return v, v }
	hx := ht.NewHeatExchangerBinding(ht.HeatExchangerConfig{ComponentID: "hx", HotNodeID: "hot", ColdNodeID: "cold", UACoefficient: 100, Effectiveness: .8, StreamCapacityRates: capacity})
	rows := []M{}
	steps := int(math.Round(12 / dt))
	stride := int(math.Round(.25 / dt))
	for i := 0; i < steps; i++ {
		t := float64(i) * dt
		phase := "active"
		vin := 28.0
		failed := false
		if t >= 4 && t < 6 {
			vin = 0
			phase = "off"
		}
		if t >= 6 && t < 8 {
			phase = "recovery"
		}
		if t >= 8 && t < 10 {
			failed = true
			phase = "failed"
		}
		if t >= 10 {
			phase = "restored"
		}
		en.Nodes["bus"].ExternalVoltage = units.Voltage(vin)
		pump.Status = component.StatusOK
		if failed {
			pump.Status = component.StatusFailed
		}
		mb.ApplyToNetwork(motor, me)
		if err := en.Solve(); err != nil {
			return nil, err
		}
		mb.ApplyToComponent(me, motor)
		mb.UpdateMotorDynamics(time.Duration(dt*float64(time.Second)), motor)
		sim.TickMechanicalCouplings()
		pb.ApplyToNetwork(pump, pe)
		if err := fn.Solve(); err != nil {
			return nil, err
		}
		pb.ApplyToComponent(pe, pump)
		hot.HeatInput = 0
		cold.HeatInput = 0
		hotBefore, coldBefore := float64(hot.Temperature), float64(cold.Temperature)
		before := float64(hot.ThermalMass)*hotBefore + float64(cold.ThermalMass)*coldBefore
		delta := float64(hot.Temperature - cold.Temperature)
		mcp, _ := capacity()
		hx.ApplyToNetwork(hxcomp, hot, cold, nil)
		hotQ, coldQ := float64(hot.HeatInput), float64(cold.HeatInput)
		q := hx.GetHeatTransfer()
		if err := tn.SolveTransient(time.Duration(dt * float64(time.Second))); err != nil {
			return nil, err
		}
		hx.ApplyToComponent(hot, cold, nil, hxcomp)
		after := float64(hot.ThermalMass)*float64(hot.Temperature) + float64(cold.ThermalMass)*float64(cold.Temperature)
		if i%stride == 0 || i == steps-1 {
			rows = append(rows, M{"t": t + dt, "phase": phase, "vin": vin, "speed": pump.MechanicalState.ShaftSpeed, "head": float64(pe.PumpHead), "flow": float64(pe.FlowRate), "hot": float64(hot.Temperature), "cold": float64(cold.Temperature), "hot_before": hotBefore, "cold_before": coldBefore, "hot_capacity": 10000, "cold_capacity": 12000, "delta_t": delta, "mcp": mcp, "q": q, "hot_q": hotQ, "cold_q": coldQ, "energy_before": before, "energy_after": after, "failed": failed})
		}
	}
	return M{"id": fmt.Sprintf("%s_%g", id, dt), "pair": id, "dt": dt, "nominal_head": head, "nominal_speed": 300, "samples": rows}, nil
}
