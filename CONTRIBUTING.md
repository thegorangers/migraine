# Contributing to Migraine

Thank you for your interest in contributing to Migraine! We appreciate your help in making this project better.

## Before You Start

- **Check existing issues and PRs** to avoid duplicating work
- **For significant changes**, create an issue first to discuss your idea and approach
- **Follow our Code of Conduct** (see [CODE_OF_CONDUCT](CODE_OF_CONDUCT.md))

## Development Environment

### Prerequisites

- **Go version**: Use the version specified in `go.mod` (check the `go` directive)
- **Task**: Install [Task](https://taskfile.dev/) for running development commands
- **golangci-lint v2.0.2**: Required for linting
- **sqlc**: Required if modifying database schemas
- **Docker**: Optional, for running PostgreSQL locally

### Setup

1. Fork the repository and clone your fork
2. Install dependencies:
   ```bash
   go mod download
   ```

3. Verify your setup:
   ```bash
   task build
   task test
   task lint
   ```

## Development Workflow

### Creating a Branch

Create a feature branch from `master`:

- `feature/<issue-number>-description` — new features
- `bugfix/<issue-number>-description` — bug fixes
- `docs/<description>` — documentation updates
- `refactor/<description>` — code refactoring

Example: `feature/42-add-mysql-support`

### Making Changes

1. **Write code** following project conventions:
   - Follow existing code style and patterns
   - Keep functions focused and reasonably sized
   - Use meaningful variable and function names

2. **Run quality checks** before committing:
   ```bash
   task generate  # If you modified SQL schemas
   task lint      # Run golangci-lint
   task test      # Run tests with race detector
   task build     # Verify the build succeeds
   ```

3. **Write tests**:
   - Add unit tests for new functionality
   - Use table-driven tests where appropriate
   - Ensure tests pass with `-race` flag
   - Maintain or improve code coverage

4. **Update documentation**:
   - Update `README.md` if adding user-facing features
   - Add/update command documentation in `docs/commands/`
   - Include code comments for complex logic

### Commit Guidelines

We follow [Conventional Commits](https://www.conventionalcommits.org/):

- `feat: add MySQL support` — new features
- `fix: resolve race condition in migration runner` — bug fixes
- `docs: update installation guide` — documentation
- `refactor: simplify changelog parser` — code refactoring
- `test: add tests for diff command` — tests
- `chore: update dependencies` — maintenance tasks

**Commit message format:**
```
<type>: <short description>

[optional body with more details]

[optional footer: "Fixes #123" or "Closes #456"]
```

### Code Quality Standards

**Linting**: All code must pass `golangci-lint` checks
- Configuration: `.golangci.yml`
- All linters enabled except: godox, ireturn, varnamelen, wrapcheck, cyclop, err113, funlen, nestif
- Custom import ordering: standard > third-party > github.com/thegorangers/migraine

**Testing**:
- Always run tests with `-race` flag
- Aim for meaningful test coverage
- Test edge cases and error conditions

**Dependencies**:
- Minimize external dependencies
- Check `depguard` rules in `.golangci.yml` for allowed packages
- Justify any new dependencies in your PR

**Code Generation**:
- If you modify SQL schemas, run `task generate` to regenerate sqlc code
- Commit generated code along with your changes

## Pull Request Process

### Before Submitting

Ensure your PR meets these requirements:

- [ ] Tests added/updated and passing locally (`task test`)
- [ ] Code formatted and linted (`task lint`)
- [ ] Dependencies tidied (`go mod tidy`)
- [ ] Documentation updated if needed
- [ ] Commit messages follow Conventional Commits
- [ ] Branch is up to date with `master`

### PR Guidelines

- **Keep PRs focused** — one feature or fix per PR
- **Write a clear description**:
  - What does this PR do?
  - Why is this change needed?
  - Link to related issues
- **Small PRs are better** — easier to review and merge
- **Include examples** if adding new commands or features
- **Update CHANGELOG** if applicable

### Review Process

- Maintainers will review your PR as soon as possible
- Be responsive to feedback and questions
- Keep discussions focused and professional
- Be patient — thorough reviews take time

### CI/CD

All PRs must pass CI checks:
- Tests on Linux, macOS, and Windows
- Linting with golangci-lint
- Build verification

If CI fails, review the logs and fix the issues.

## Project-Specific Guidelines

### Architecture Patterns

- **Repository pattern** for database access (see `internal/storages/`)
- **Use case pattern** for business logic (see `internal/usecases/`)
- **Dependency injection** via `internal/app/app.go`

### Error Handling

- Use `errors.Join` for combining multiple errors
- Wrap errors with context using `fmt.Errorf` with `%w`
- Handle rollback scenarios properly in transaction code

### Logging

- Use structured logging with `slog`
- Log at appropriate levels (debug, info, warn, error)
- Include relevant context in log messages

### SQL and Migrations

- Use sqlc for type-safe database access
- Write both `up` and `down` migrations
- Configure transaction behavior in `changelog.yml` (not in migration files)
- Test migrations both up and down

## Reporting Security Issues

**Do not report security vulnerabilities publicly.**

- Use GitHub Security Advisories (if enabled)
- Or contact maintainers privately at: [devs@gorangers.dev](mailto:devs+github@gorangers.dev)
- Provide detailed information to help us reproduce and fix the issue

## Getting Help

- **Questions?** Open a [discussion](https://github.com/thegorangers/migraine/discussions)
- **Found a bug?** Open an [issue](https://github.com/thegorangers/migraine/issues)
- **Need support?** Check existing issues or create a new one

## License

By contributing to Migraine, you agree that your contributions will be licensed under the same license as the project (see `LICENSE` file).

---

Thank you for contributing to Migraine! Your efforts help make database migrations less painful for everyone.