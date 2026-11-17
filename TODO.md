# TODO

Changes and fixes to do

## Backend

[x] B1. Fix social callback so it doesn't login a different account instead of linking to the already logged in one
[x] B2. Add username changing and dedicated enpoints for email changing and password changing
[x] B3. ^^^ make sure "set credentials" can not be used when user already has credentials
[x] B4. Add Developers to returned fields for game details. Maybe publisher too
[ ] B5. Write tests for Optional auth middleware and Connected accounts enpoint
[x] B6. Add completed/retired/shelved etc. to stats response
[x] B7. Add follows and follow feed
[x] B8. Add lists and favourite games
[ ] B9. Write tests for endpoints added in B2
[x] B10. Add vanity endpoints for front page, like this week's releases etc

## Frontend

[x] F1. (Needs B2, B3) Add sections for changing username, changing email, changing password to settings and hide "set credentials" when user can't use it
[ ] F2. Replace arrows -> <- with svgs for GameDetails screenshots and reviews (and any other pagination-related stuff if exists)
[ ] F3. (Needs B8) Add profile view showing stats, favorite games, lists, recent changes to library, recent reviews (or most kudos?); remove stats from library view ->> make sure it works for /me and /me/library ->> include favorite games since i forgor
[ ] F4. (Needs B4) Include developers and publishers in game details
[x] F5. (Needs B6) Include other statuses in stats
