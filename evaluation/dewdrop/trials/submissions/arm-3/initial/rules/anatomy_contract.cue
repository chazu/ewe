expected_roles: {"stator": "stator", "rotor": "rotor", "bearing_front": "bearing", "bearing_rear": "bearing", "containment_shell": "housing", "impeller": "impeller", "pump_housing": "pressure_vessel", "controller_board": "pcb"}
expected_causes: {"pump_bearing_wear": ["bearing_front", "bearing_rear"], "motor_burnout": ["stator"], "seal_degradation": ["containment_shell"], "impeller_erosion": ["impeller"], "controller_failure": ["controller_board"]}

good: [for schema in schemas {
 matches: [for id, typ in expected_roles {
  found: [for r in schema.roles if r.id==id && r.type==typ && r.quantity==1 && r.required {r}]
  ok: len(found)==1
 }]
 bad: [for m in matches if !m.ok {m}]
 valid: len(schema.roles)==8 && len(bad)==0
}]
ok: len(schemas)==1 && len([for g in good if g.valid {g}])==1

if ok {verdict: "satisfied"}
if !ok {verdict: "violated"}

