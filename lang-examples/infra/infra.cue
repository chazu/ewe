package infra

// Ordinary CUE: Ewe imports these definitions without changing their meaning.
#Service: {
	name: string
	environment: "dev" | "production"
	replicas: int & >=1
}

#Production: #Service & {
	environment: "production"
	replicas: >=2
}
