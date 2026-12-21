"""Additive editor-neutral API contract; never execute model-generated shell commands."""
import json
from typing import Literal
from pydantic import BaseModel, ConfigDict, Field, model_validator
class Action(BaseModel):
    model_config = ConfigDict(extra='forbid', allow_inf_nan=False)
    op: Literal['remove_range','caption','reframe','detect_silence']
    start: float | None = Field(default=None, ge=0)
    end: float | None = Field(default=None, ge=0)
    language: Literal['si','en'] | None = None
    aspect: Literal['9:16','16:9','1:1'] | None = None
    @model_validator(mode='after')
    def fields(self):
        expected = {'remove_range':{'start','end'},'caption':{'language'},'reframe':{'aspect'},'detect_silence':set()}[self.op]
        actual = {k for k,v in self.model_dump().items() if k!='op' and v is not None}
        if expected != actual or (self.op=='remove_range' and self.end<=self.start):
            raise ValueError('invalid action parameters')
        return self
class Plan(BaseModel):
    model_config = ConfigDict(extra='forbid')
    actions: list[Action] = Field(min_length=1,max_length=100)
def parse_plan(raw: str, duration: float | None=None):
    plan=Plan.model_validate_json(raw)
    if duration is not None and any(a.end is not None and a.end>duration for a in plan.actions):
        raise ValueError('range outside timeline')
    return plan
