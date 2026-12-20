from app.rules.cycle import OUTPUT, export_rules


def test_offline_contraindications_match_python_rules():
    assert OUTPUT.read_text(encoding="utf-8") == export_rules()
