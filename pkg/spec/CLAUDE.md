# ObserveSpec

- `spec.Parse` is the only validation entry point and accepts only the evolved Spec shape.
- `spec.ApplyPanelPatch` is the only panel-patch merge and ends in `Parse`; it checks a raw `gridPos` against the schema first and reports an overlap at the patched panel, so `failing_panels` names the caller's change (`TestAnOverlapIsReportedAtThePatchedPanel`).
