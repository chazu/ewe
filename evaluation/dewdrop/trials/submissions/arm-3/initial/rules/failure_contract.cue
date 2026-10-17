expected_roles: {"stator": "stator", "rotor": "rotor", "bearing_front": "bearing", "bearing_rear": "bearing", "containment_shell": "housing", "impeller": "impeller", "pump_housing": "pressure_vessel", "controller_board": "pcb"}
expected_causes: {"pump_bearing_wear": ["bearing_front", "bearing_rear"], "motor_burnout": ["stator"], "seal_degradation": ["containment_shell"], "impeller_erosion": ["impeller"], "controller_failure": ["controller_board"]}

checks: [for mechanism, roles in expected_causes {
 found: [for p in profile if p.mechanism==mechanism {
  missing: [for role in roles if !list.Contains(p.roles,role) {role}]
  valid: len(p.roles)==len(roles) && len(missing)==0 && p.weight==1 && p.hazard_modifier==1
 }]
 valid: len(found)==1 && len([for f in found if f.valid {f}])==1
}]
ok: len(profile)==5 && len([for c in checks if !c.valid {c}])==0

if ok {verdict: "satisfied"}
if !ok {verdict: "violated"}

