package cli

const helpText = `LegacyScope
Static analysis for legacy enterprise applications.

Usage:
  legacyscope <command> [options]

Commands:
  analyze     Analyze a source project
  impact      Analyze the impact of a change

Options:
  -h, --help       Show help
  -v, --version    Show version
`

const analyzeHelpText = `Analyze a source project and write a JSON report.

Usage:
  legacyscope analyze <project> [options]

Arguments:
  <project>    Root directory of the project

Options:
  --name <name>      Project name to show in the report
  --output <file>    Write the report to a new file instead of standard output
  --overwrite        Replace the file given with --output if it exists
  -h, --help         Show help
`

const impactHelpText = `Analyze the impact of a change to one entity and write a JSON report.

Usage:
  legacyscope impact <project> --target <entity id> [options]

Arguments:
  <project>    Root directory of the project

Options:
  --target <entity id>    Entity to change, such as column:CUSTOMERS.CUSTOMER_ID (required)
  --name <name>           Project name to show in the report
  --output <file>         Write the report to a new file instead of standard output
  --overwrite             Replace the file given with --output if it exists
  -h, --help              Show help
`
