"""The settings.yaml a trial home carries.

Separate from agent.py, and importing nothing from Harbor, because it decides
where the provider credential goes: it has to be testable without a benchmark
harness installed.
"""

import json
from typing import Any

# The file never holds the key. Anything in the task container can read it,
# the task's own verifier included, so it holds this canary where the key would
# be and names MODEL_KEY_ENV in api_key_env; the key travels in that variable,
# which the runtime keeps from the commands the Agent starts. Both values
# mirror evaluation/adapter/home.go, and a Go test holds them equal.
CONFIG_CANARY = "sk-buildmax-eval-canary-not-a-credential"
MODEL_KEY_ENV = "EVAL_MODEL_API_KEY"

# BuildMax reasoning levels, from internal/config/config.go. Harbor's own
# leaderboard vocabulary is wider — it carries xhigh and max — and an unknown
# level is refused rather than mapped down: a subject recorded as running at
# "max" that actually ran at "high" cannot be re-run against its own result.
REASONING_LEVELS = frozenset({"off", "low", "medium", "high"})

# Harbor provider slug -> BuildMax wire protocol, from
# internal/core/llm/provider.go. A BuildMax provider names a protocol, not a
# vendor, so anything reached over OpenAI Chat Completions is openai_compatible
# whoever serves it.
PROVIDERS = {
    "anthropic": "anthropic",
    "openai": "openai",
    "ollama": "ollama",
}
DEFAULT_PROVIDER = "openai_compatible"

# The one protocol a trial home can name without a credential: BuildMax reaches
# a local daemon, so there is nothing to authenticate against.
KEYLESS_PROVIDERS = frozenset({"ollama"})

# Every protocol BuildMax implements. A gateway is reached over more than one of
# them — OpenRouter serves Chat Completions and the vendors' own shapes — so
# which one a trial speaks is a choice the caller can state rather than a fact
# about the slug Harbor was given.
PROTOCOLS = frozenset({*PROVIDERS.values(), DEFAULT_PROVIDER})


def map_provider(slug: str | None) -> str:
    """Map a Harbor provider slug onto the protocol BuildMax speaks to it."""
    return PROVIDERS.get(slug or "", DEFAULT_PROVIDER)


def model_id(model_name: str) -> str:
    """Strip the provider prefix Harbor added, and only that one.

    Harbor is given ``<provider>/<model>`` and splits it on the first slash.
    The model half can hold slashes of its own — a gateway names models
    ``openai/gpt-5.6-luna``, and that whole string is the id the endpoint
    expects. Taking the last segment instead of the first split would send
    ``gpt-5.6-luna`` to a gateway that has never heard of it, so the trial would
    fail at the provider with an error about the model rather than about the
    adapter that mangled it.
    """
    return model_name.split("/", 1)[-1]


def validate_protocol(name: str | None) -> str | None:
    """Check a protocol the caller named, rather than inferring one."""
    if name is None or name in PROTOCOLS:
        return name
    raise ValueError(
        f"Invalid provider {name!r} for buildmax. "
        f"Valid values: {', '.join(sorted(PROTOCOLS))}"
    )


def validate_reasoning(level: str | None) -> str | None:
    if level is None or level in REASONING_LEVELS:
        return level
    raise ValueError(
        f"Invalid reasoning_effort {level!r} for buildmax. "
        f"Valid values: {', '.join(sorted(REASONING_LEVELS))}"
    )


PRICING_RATES = (
    "input_per_mtok",
    "cache_read_per_mtok",
    "cache_write_per_mtok",
    "output_per_mtok",
)


def validate_pricing(pricing: dict[str, Any] | None) -> dict[str, Any] | None:
    """Check a price list before a trial runs on it.

    An unpriced run reports its cost as unavailable, which is honest. A run
    priced with a currency nobody named, or with a rate that is not a number,
    reports a figure that looks exact and is not — and it would do so after the
    money was already spent. So the shape is checked up front.
    """
    if pricing is None:
        return None
    if not isinstance(pricing, dict):
        raise ValueError(f"pricing must be a JSON object, got {type(pricing).__name__}")
    if not pricing.get("currency"):
        raise ValueError("pricing needs a currency; rates with no currency price nothing")
    unknown = set(pricing) - {"currency", *PRICING_RATES}
    if unknown:
        raise ValueError(
            f"unknown pricing field(s) {sorted(unknown)}; "
            f"valid rates are {', '.join(PRICING_RATES)}"
        )
    for rate in PRICING_RATES:
        value = pricing.get(rate)
        if value is None:
            continue
        try:
            float(value)
        except (TypeError, ValueError):
            raise ValueError(f"pricing.{rate} is not a number: {value!r}") from None
    return pricing


def render_settings(
    *,
    model: str,
    provider: str,
    base_url: str | None = None,
    api_key: str | None = None,
    context_window: int | None = None,
    max_tokens: int | None = None,
    reasoning: str | None = None,
    pricing: dict[str, Any] | None = None,
) -> str:
    """Render the one model entry a trial home holds.

    Nothing else goes in it. docs/design/evaluation-system.md section 2.1 lists
    local settings, hooks, plugins, and permissions among the things that
    silently change what a benchmark measures, and a home holding only this has
    none of them to inherit. The key set mirrors the settingsModel struct in
    evaluation/adapter/home.go, and a test there holds this file to it.
    """
    if not model:
        raise ValueError("a trial home needs a model")
    if provider not in KEYLESS_PROVIDERS and not api_key:
        # Checked before the endpoint, because Harbor returns a provider's
        # default base URL only when it also resolved that provider's key: a
        # missing key arrives here disguised as a missing endpoint, and the
        # reader is sent to set the wrong variable.
        raise ValueError(
            f"provider {provider!r} needs an api_key. Harbor resolves it from "
            "the environment that started the run; a home without one makes the "
            "CLI refuse to start, after the trial's container is already built."
        )
    if provider == DEFAULT_PROVIDER and not base_url:
        raise ValueError(
            f"provider {provider!r} needs an endpoint. Set the provider's base-url "
            "environment variable, or use a provider BuildMax speaks natively: "
            f"{', '.join(sorted(PROVIDERS))}"
        )

    lines = [
        # Trial stderr is diagnostic output Harbor keeps; info-level logs would
        # bury a real failure in ordinary progress.
        "log_level: error",
        "models:",
        f"  - model: {_yaml_str(model)}",
        f"    name: {_yaml_str(model)}",
        f"    provider: {_yaml_str(provider)}",
    ]
    if base_url:
        lines.append(f"    api_url: {_yaml_str(base_url)}")
    if api_key:
        lines.append(f"    api_key: {_yaml_str(CONFIG_CANARY)}")
        lines.append(f"    api_key_env: {_yaml_str(MODEL_KEY_ENV)}")
    if context_window:
        lines.append(f"    context_window: {int(context_window)}")
    if max_tokens:
        lines.append(f"    max_tokens: {int(max_tokens)}")
    if reasoning:
        lines.append(f"    reasoning: {_yaml_str(reasoning)}")
    if pricing:
        # Rates are quoted, because BuildMax parses them as decimals: a price
        # written as a bare YAML number becomes a float on the way in, and a
        # rate in millionths loses its last digits to that.
        lines.append("    pricing:")
        lines.append(f"      currency: {_yaml_str(pricing['currency'])}")
        for rate in PRICING_RATES:
            if pricing.get(rate) is not None:
                lines.append(f"      {rate}: {_yaml_str(str(pricing[rate]))}")
    return "\n".join(lines) + "\n"


def _yaml_str(value: Any) -> str:
    """Quote a scalar as YAML.

    A JSON string is a valid YAML double-quoted scalar, so this is exact rather
    than a hand-rolled escape — and that matters: an API key is one of the
    values going through it.
    """
    return json.dumps(value)
