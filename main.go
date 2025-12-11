package main

import _ "github.com/lib/pq"
import (
	"fmt"
	"errors"
	"os"
	"io"
	"net/http"
	"database/sql"
	"context"
	"html"
	"time"
	"encoding/xml"
	"strconv"
	"github.com/VinMeld/gator/internal/config"
	"github.com/VinMeld/gator/internal/database"
	"github.com/google/uuid"
)

const gator = "gator"

type state struct {
	db *database.Queries
	cfg *config.Config
}

type command struct {
	name string
	args []string
}

type commands struct {
	registeredCommands map[string]func(*state, command) error
}

type RSSFeed struct {
	Channel struct {
		Title       string    `xml:"title"`
		Link        string    `xml:"link"`
		Description string    `xml:"description"`
		Item        []RSSItem `xml:"item"`
	} `xml:"channel"`
}

type RSSItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
}


func (c *commands) run(s *state, cmd command) error {
	cmdName := cmd.name
	commandToRun := c.registeredCommands[cmdName]
	return commandToRun(s, cmd)
}

func (c *commands) register(name string, f func(*state, command) error ) {
	c.registeredCommands[name] = f
}

func handlerLogin(s *state, cmd command) error {
	if len(cmd.args) < 3 {
		return errors.New("Needs to be an argument with the function!")
	}
	username := cmd.args[2]
	ctx := context.Background()
	_, err := s.db.GetUser(ctx, NS(username))
	if err != nil {
		return err
	}
	if err := s.cfg.SetUser(username); err != nil {
		return err
	}
	fmt.Printf("User %s has been logged in!\n", s.cfg.Current_User_Name)
	return nil
}

func NS (s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

func NSS (ns sql.NullString) string  {
	if !ns.Valid {
		return ""
	}
	return ns.String
}
func handleDatabaseRegister (s *state, cmd command) error {
	if len(cmd.args) < 3 {
		return errors.New("Needs to be an argument with the function!")
	}
	username := cmd.args[2]
	fmt.Printf("Registering %s!\n", username)
	ctx := context.Background()
	id := uuid.New()
	curr_time := time.Now()
	user := database.CreateUserParams{
		ID: id,
		CreatedAt: curr_time,
		UpdatedAt: curr_time,
		Name: NS(username),
	}
	_, err := s.db.CreateUser(ctx, user)
	if err != nil {
		return err
	}
	if err := s.cfg.SetUser(username); err != nil {
		return err
	}
	fmt.Println("Registration complete!\n")
	return nil
}

func handleResetUsers(s *state, cmd command) error {
	ctx := context.Background()
	err := s.db.ResetUser(ctx)
	return err
}

func handleGetUsers(s *state, cmd command) error {
	ctx := context.Background()
	users, err := s.db.GetUsers(ctx)
	if err != nil {
		return err
	}
	for _, user := range users {
		currUserName := NSS(user.Name)
		if currUserName == s.cfg.Current_User_Name {
			fmt.Printf("* %s (current)\n", currUserName)
		} else {
			fmt.Printf("* %s\n", currUserName)
		}

	}
	return nil
}

func fetchFeed(ctx context.Context, feedURL string) (*RSSFeed, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", feedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", gator)
	client := http.DefaultClient
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	rssFeed := &RSSFeed{}
	err = xml.Unmarshal(data, rssFeed)
	if err != nil {
		return nil, err
	}
	rssFeed.Channel.Title = html.UnescapeString(rssFeed.Channel.Title)
	rssFeed.Channel.Description = html.UnescapeString(rssFeed.Channel.Description)
	for _, item := range rssFeed.Channel.Item {
		item.Title = html.UnescapeString(item.Title)
		item.Description = html.UnescapeString(item.Description)
	}
	return rssFeed, nil
}

func scrapeFeeds (s *state) error {
	fmt.Println("Getting next feed to fetch...")
	nextFeedToFetch, err := s.db.GetNextFeedToFetch(context.Background())
	if err != nil {
		return err
	}
	time := time.Now()
	fmt.Printf("Fetching feed with URL: %s\n", nextFeedToFetch.Url.String)
	_, err = s.db.MarkFeedFetched(context.Background(), database.MarkFeedFetchedParams{ UpdatedAt: time, LastFetchedAt: sql.NullTime{Time: time, Valid: true}, ID: nextFeedToFetch.ID})
	if err != nil {
		fmt.Printf("Error marking feed as fetched: %v\n", err)
		return err
	}
	rssFeed, err := fetchFeed(context.Background(), nextFeedToFetch.Url.String)
	fmt.Printf("Fetched feed: %s\n", rssFeed.Channel.Title)
	postParams := database.CreatePostsParams {
		ID: uuid.New(),
		CreatedAt: time,
		UpdatedAt: time,
		Title: NS(rssFeed.Channel.Title),
		Url: NS(nextFeedToFetch.Url.String),
		Description: NS(rssFeed.Channel.Description),
		PublishedAt: time,
		FeedID: nextFeedToFetch.ID,
	}
	_, err = s.db.CreatePosts(context.Background(), postParams)
	if err != nil {
		return err
	}

	return nil
}

func handleAggregation(s *state, cmd command) error {
	if len(cmd.args) < 3 {
		return errors.New("Needs to be an argument with the function!")
	}
	time_between_reqs := cmd.args[2]
	timeBetweenReqsDuration, err := time.ParseDuration(time_between_reqs)
	if err != nil {
		return err
	}
	ticker := time.NewTicker(timeBetweenReqsDuration)
	for ; ; <-ticker.C {
		fmt.Println("Scraping feeds...")
		err := scrapeFeeds(s)
		if err != nil {
			return err
		}
	}
	return nil
}

func handleAddFeed (s *state, cmd command, user database.User) error {
	if len(cmd.args) < 4 {
		return errors.New("Needs to be more arguments with the function!")
	}
	ctx := context.Background()
	feedName := cmd.args[2]
	url := cmd.args[3]
	fmt.Printf("Created feed %s!\n", feedName)
	user_id := user.ID
	id := uuid.New()
	curr_time := time.Now()
	feed := database.CreateFeedParams{
		ID: id,
		CreatedAt: curr_time,
		UpdatedAt: curr_time,
		Name: NS(feedName),
		Url: NS(url),
		UserID: user_id,
	}
	feedAdded, err := s.db.CreateFeed(ctx, feed)
	if err != nil {
		return err
	}
	feedFollowID := uuid.New()
	curr_time = time.Now()
	feedFollow := database.CreateFeedFollowParams {
		ID: feedFollowID,
		CreatedAt: curr_time,
		UserID: user_id,
		FeedID: id,
	}
	if err != nil {
		return err
	}
	_, err = s.db.CreateFeedFollow(ctx, feedFollow)
	if err != nil {
		return err
	}
	fmt.Println("Feed added!\n")
	fmt.Printf("Feed ID: %s\nFeed Name: %s\nFeed URL: %s\n", feedAdded.ID, NSS(feedAdded.Name), NSS(feedAdded.Url))

	return nil
}

func handleFeeds (s *state, cmd command) error {
	ctx := context.Background()
	fmt.Printf("Listing feeds!\n")
	feedsList, err := s.db.GetFeeds(ctx)
	if err != nil {
		return err
	}
	for _, feed := range feedsList {
		user, err := s.db.GetUserByID(ctx, feed.UserID)
		if err != nil {
			return err
		}
		fmt.Printf("Feed ID: %s\nFeed Name: %s\nFeed URL: %s\nCreated By %s\n", feed.ID, NSS(feed.Name), NSS(feed.Url), NSS(user.Name))
	}

	return nil
}

func handleFollow (s *state, cmd command, user database.User) error {
	if len(cmd.args) < 3 {
		return errors.New("Needs to be a argument with the function!")
	}
	ctx := context.Background()
	url := cmd.args[2]
	user_id := user.ID
	feed, err := s.db.GetFeedByURL(ctx, NS(url))
	if err != nil {
		return err
	}
	feed_id := feed.ID
	fmt.Printf("User: %s will follow Feed:%s\n", NSS(user.Name), NSS(feed.Name))
	fmt.Printf("Feed ID: %v\n", feed.ID)
	id := uuid.New()
	curr_time := time.Now()
	feedFollow := database.CreateFeedFollowParams {
		ID: id,
		CreatedAt: curr_time,
		UserID: user_id,
		FeedID: feed_id,
	}
	feedAdded, err := s.db.CreateFeedFollow(ctx, feedFollow)
	if err != nil {
		return err
	}
	fmt.Printf("User %s now following Feed: %s!\n", NSS(feedAdded.Name), NSS(feedAdded.Name_2))

	return nil
}

func handleFollowing (s *state, cmd command, user database.User) error {
	ctx := context.Background()
	user_id := user.ID
	followingList, err := s.db.GetFeedFollowsForUser(ctx, user_id)
	if err != nil {
		return err
	}
	fmt.Printf("User %s is following Feeds:\n", NSS(user.Name))
	for _, following := range(followingList) {
		fmt.Printf("Feed: %s!\n", NSS(following.FeedName))
	}

	return nil
}

func handleUnfollow (s *state, cmd command, user database.User) error {
	if len(cmd.args) < 3 {
		return errors.New("Needs to be a argument with the function!")
	}
	ctx := context.Background()
	url := cmd.args[2]
	user_id := user.ID
	feed, err := s.db.GetFeedByURL(ctx, NS(url))
	if err != nil {
		return err
	}
	feed_id := feed.ID
	fmt.Printf("User: %s will follow Feed:%s\n", NSS(user.Name), NSS(feed.Name))
	fmt.Printf("Feed ID: %v\n", feed.ID)
	feedDeleteParms := database.DeleteFeedParams {
		UserID: user_id,
		FeedID: feed_id,
	}
	err = s.db.DeleteFeed(ctx, feedDeleteParms)
	if err != nil {
		return err
	}
	fmt.Printf("Feed deleted!\n")

	return nil
}

func handleBrowse (s *state, cmd command) error {
	if len(cmd.args) < 3 {
		return errors.New("Needs to be a argument with the function!")
	}
	limit := cmd.args[2]
	limitNum, err := strconv.Atoi(limit)
	if err != nil {
		return err
	}
	posts, err := s.db.GetUsersPosts(context.Background(), int32(limitNum))

	if err != nil {
		return err
	}
	for _, post := range posts {
		fmt.Printf("Title: %s\nURL: %s\nDescription: %s\nPublished At: %s\n\n", NSS(post.Title), NSS(post.Url), NSS(post.Description), post.PublishedAt.String())
	}
	return nil
}


func middlewareLoggedIn(handler func(s *state, cmd command, user database.User) error) func(*state, command) error {
	return func (s *state, cmd command) error {
		user, err := s.db.GetUser(context.Background(), NS(s.cfg.Current_User_Name))
		if err != nil {
			return err
		}
		return handler(s, cmd, user)
	}
}

func main() {
	var currState state
	listOfCommands := commands{
		registeredCommands: make(map[string]func(*state, command) error),
	}
	currCfg, err := config.Read()
	if err != nil {
		fmt.Printf("Error occurred while reading config, %v\n", err)
	}
	currState.cfg = currCfg
	dbURL := "postgres://vmeldrum@localhost:5432/gator?sslmode=disable"
	db, err := sql.Open("postgres", dbURL)
	dbQueries := database.New(db)
	currState.db = dbQueries
	listOfCommands.register("login", handlerLogin)
	listOfCommands.register("register", handleDatabaseRegister)
	listOfCommands.register("reset", handleResetUsers)
	listOfCommands.register("users", handleGetUsers)
	listOfCommands.register("agg", handleAggregation)
	listOfCommands.register("addfeed", middlewareLoggedIn(handleAddFeed))
	listOfCommands.register("feeds", handleFeeds)
	listOfCommands.register("follow", middlewareLoggedIn(handleFollow))
	listOfCommands.register("following", middlewareLoggedIn(handleFollowing))
	listOfCommands.register("unfollow", middlewareLoggedIn(handleUnfollow))
	listOfCommands.register("browse", handleBrowse)

	if len(os.Args) < 2 {
		fmt.Println("Error! Only one argument received!")
		os.Exit(1)
		return
	}
	commandName := os.Args[1]
	currentCommand := command {
		name: commandName,
		args: os.Args,
	}
	err = listOfCommands.run(&currState, currentCommand)
	if err != nil {
		fmt.Printf("There was an issue! %v\n", err)
		os.Exit(1)
	}
	os.Exit(0)
  
}




