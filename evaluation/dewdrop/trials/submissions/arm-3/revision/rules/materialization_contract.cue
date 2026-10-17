expected_roles: {"stator": "stator", "rotor": "rotor", "bearing_front": "bearing", "bearing_rear": "bearing", "containment_shell": "housing", "impeller": "impeller", "pump_housing": "pressure_vessel", "controller_board": "pcb"}
expected_causes: {"pump_bearing_wear": ["bearing_front", "bearing_rear"], "motor_burnout": ["stator"], "seal_degradation": ["containment_shell"], "impeller_erosion": ["impeller"], "controller_failure": ["controller_board"]}

checks: [for model in models {
 mechanisms: [for mechanism, allowed in expected_causes {
  found: [for o in model.outcomes if o.mechanism==mechanism {
   roles: [for id, typ in expected_roles {
    count: len([for part in o.parts if part.id==id && part.type==typ {part}])
   }]
   valid: len(o.parts)==8 && len([for r in roles if r.count!=1 {r}])==0 && list.Contains(allowed,o.failed_role)
  }]
  valid: len(found)==1 && len([for f in found if f.valid {f}])==1
 }]
 valid: len(model.outcomes)==5 && len([for m in mechanisms if !m.valid {m}])==0
}]
ok: len(models)==1 && len([for c in checks if c.valid {c}])==1

if ok {verdict: "satisfied"}
if !ok {verdict: "violated"}

