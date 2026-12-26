local prefix = "automods/balatrobot/src/lua/endpoints/"
SMODS = {load_file = function (name) return loadfile("automods/balatrobot/"..name) end}
BB_ERROR_NAMES={BAD_REQUEST="BAD_REQUEST",NOT_ALLOWED="NOT_ALLOWED"}
sendDebugMessage=function()end
Event=function(x) return x end
local states={SHOP=1, BLIND_SELECT=2, ROUND_EVAL=3, SMODS_BOOSTER_OPENED=4, SELECTING_HAND=5}
local trigger,answer
local function callback(s) assert(not answer);answer=s end
local function reset()
  answer=nil
  trigger=nil
  G={STATES=states,STATE=4, STATE_COMPLETE=true,CONTROLLER={}, GAME={pack_choices=1,blind_on_deck='Big'},blind_select_opts={},jokers={config={card_count=0,card_limit=5},cards={}},pack_cards={cards={{ability={set="Joker"}}},config={card_count=1}},
    FUNCS={skip_booster=function()end,use_card=function()end,sell_card=function()end},
    E_MANAGER={add_event=function(_,e) trigger=e.func end}}
  BB_GAMESTATE={get_gamestate=function() return {state=G.STATE} end}
end
reset()
local endpoint=dofile(prefix.."pack.lua")
local clock,used=0,0
love={timer={getTime=function()return clock end}}
SMODS.OPENED_BOOSTER={config={center={draw_hand=false}}}
G.pack_cards.cards[1].ability={set="Spectral",name="Black Hole"}
G.FUNCS.use_card=function() used=used+1 end
endpoint.execute({card=0},callback)
assert(used==1 and trigger and not answer)
G.pack_cards=nil;G.STATE=states.SHOP
assert(trigger() and answer.state==states.SHOP)
reset()
G.hand={config={card_limit=8},cards={},T={x=1}}
SMODS.OPENED_BOOSTER.config.center.draw_hand=true
G.FUNCS.use_card=function() used=used+1 end
endpoint.execute({card=0},callback)
assert(not trigger() and not answer and used==1)
clock=5
assert(trigger() and answer.name=="NOT_ALLOWED" and used==1)
SMODS.OPENED_BOOSTER=nil
print("PASS Black Hole in Celestial pack, no false hand wait, missing hand bounded")
for _,args in ipairs({{card=0},{skip=true}}) do
  for _,dst in ipairs({1,2,3,4}) do
    reset()
    endpoint.execute(args,callback)
    assert(trigger and not trigger() and not answer)
    G.pack_cards=nil
    assert(not trigger() and not answer)
    G.STATE=dst
    if dst==4 then G.pack_cards={cards={{ability={set="Joker"}}}} end
    assert(trigger() and answer.state==dst)
  end
end
reset()
G.GAME.pack_choices=2
table.insert(G.pack_cards.cards,{ability={set='Joker'}})
endpoint.execute({card=0},callback)
G.GAME.pack_choices=1
assert(not trigger() and not answer)
table.remove(G.pack_cards.cards,1)
assert(trigger() and answer.state==4)
reset()
G.jokers.config.card_count=5
endpoint.execute({card=0},callback)
assert(answer.name=='NOT_ALLOWED')
answer=nil
G.pack_cards.cards[1].edition={negative=true}
endpoint.execute({card=0},callback)
assert(trigger and not answer)
print("PASS pack pick/skip, blind selection, Double Tag, shop, multiple choices, joker slots")
local sell=dofile(prefix.."sell.lua")
for _,state in ipairs({1,2,4,5}) do
  reset()
  G.STATE=state
  G.jokers.cards={{sort_id=4,can_sell_card=function()return false end,ability={name="Eternal"},sell_cost=1}}
  G.jokers.config.card_count=1
  sell.execute({joker=0},callback)
  assert(answer.name=='NOT_ALLOWED' and not trigger)
  answer=nil
  G.jokers.cards[1].can_sell_card=function()return true end
  sell.execute({joker=0},callback)
  assert(trigger and not trigger())
  G.jokers.cards[1]={sort_id=5}
  assert(trigger() and answer.state==state)
end
print("PASS legal sales in pack, blind, hand and shop, Eternal blocked")
